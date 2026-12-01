package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

const httpGenerationDrainTimeout = 30 * time.Second

type connectionGeneration struct {
	connections chan net.Conn
	done        chan struct{}
	once        sync.Once
	mu          sync.Mutex
	closed      bool
}

func newConnectionGeneration() *connectionGeneration {
	return &connectionGeneration{connections: make(chan net.Conn, 128), done: make(chan struct{})}
}

func (g *connectionGeneration) close() {
	g.once.Do(func() {
		close(g.done)
		g.mu.Lock()
		g.closed = true
		for {
			select {
			case connection := <-g.connections:
				_ = connection.Close()
			default:
				g.mu.Unlock()
				return
			}
		}
	})
}

type generationListener struct {
	address    net.Addr
	generation *connectionGeneration
}

func (l *generationListener) Accept() (net.Conn, error) {
	select {
	case connection := <-l.generation.connections:
		return connection, nil
	case <-l.generation.done:
		return nil, net.ErrClosed
	}
}

func (g *connectionGeneration) enqueue(connection net.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		_ = connection.Close()
		return
	}
	select {
	case g.connections <- connection:
	case <-g.done:
		_ = connection.Close()
	}
}

func (l *generationListener) Close() error {
	l.generation.close()
	return nil
}

func (l *generationListener) Addr() net.Addr { return l.address }

type reloadableHTTPServer struct {
	listener net.Listener
	mu       sync.Mutex
	current  *http.Server
	active   *connectionGeneration
	closed   bool
	serveErr chan error
	done     chan struct{}
	drainWG  sync.WaitGroup
}

func startReloadableHTTPServer(listener net.Listener, server *http.Server, serve func(*http.Server, net.Listener) error) *reloadableHTTPServer {
	reloadable := &reloadableHTTPServer{
		listener: listener,
		current:  server,
		active:   newConnectionGeneration(),
		serveErr: make(chan error, 1),
		done:     make(chan struct{}),
	}
	go reloadable.acceptConnections()
	reloadable.startGeneration(server, reloadable.active, serve)
	return reloadable
}

func (s *reloadableHTTPServer) acceptConnections() {
	defer close(s.done)
	for {
		connection, err := s.listener.Accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if !closed && !errors.Is(err, net.ErrClosed) {
				select {
				case s.serveErr <- err:
				default:
				}
			}
			return
		}
		s.mu.Lock()
		generation := s.active
		if s.closed || generation == nil {
			s.mu.Unlock()
			_ = connection.Close()
			continue
		}
		s.mu.Unlock()
		generation.enqueue(connection)
	}
}

func (s *reloadableHTTPServer) startGeneration(server *http.Server, generation *connectionGeneration, serve func(*http.Server, net.Listener) error) {
	virtualListener := &generationListener{address: s.listener.Addr(), generation: generation}
	go func() {
		if err := serve(server, virtualListener); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			select {
			case s.serveErr <- err:
			default:
			}
		}
	}()
}

func (s *reloadableHTTPServer) ServeErrors() <-chan error { return s.serveErr }

func (s *reloadableHTTPServer) Done() <-chan struct{} { return s.done }

func waitReloadableHTTPServer(server *reloadableHTTPServer) error {
	select {
	case err := <-server.serveErr:
		return err
	case <-server.done:
		select {
		case err := <-server.serveErr:
			return err
		default:
			return nil
		}
	}
}

func (s *reloadableHTTPServer) Replace(server *http.Server, serve func(*http.Server, net.Listener) error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	oldServer := s.current
	oldGeneration := s.active
	newGeneration := newConnectionGeneration()
	if oldServer != nil && oldGeneration != nil {
		s.drainWG.Add(1)
	}
	s.active = newGeneration
	s.current = server
	s.mu.Unlock()

	s.startGeneration(server, newGeneration, serve)
	if oldServer != nil && oldGeneration != nil {
		go func() {
			defer s.drainWG.Done()
			ctx, cancel := context.WithTimeout(context.Background(), httpGenerationDrainTimeout)
			defer cancel()
			if err := oldServer.Shutdown(ctx); err != nil {
				_ = oldServer.Close()
			}
			oldGeneration.close()
		}()
	}
}

func (s *reloadableHTTPServer) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	server := s.current
	generation := s.active
	s.mu.Unlock()

	listenerErr := s.listener.Close()
	var serverErr error
	if server != nil {
		serverErr = server.Shutdown(ctx)
	}
	if generation != nil {
		generation.close()
	}
	drained := make(chan struct{})
	go func() {
		s.drainWG.Wait()
		close(drained)
	}()
	select {
	case <-drained:
	case <-ctx.Done():
		if server != nil {
			_ = server.Close()
		}
	}
	return errors.Join(listenerErr, serverErr)
}
