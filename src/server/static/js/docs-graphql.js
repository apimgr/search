(function() {
    'use strict';

    var mount = document.getElementById('graphiql');
    if (!mount) return;

    var assetURL = new URL(import.meta.url);
    var workerDirectory = new URL('../vendor/graphiql/workers/', assetURL);
    var assetVersion = assetURL.searchParams.get('v');
    window.MonacoEnvironment = {
        getWorker: function(_moduleId, label) {
            var filename = label === 'graphql' ? 'graphql.worker.js' : label === 'json' ? 'json.worker.js' : 'editor.worker.js';
            var workerURL = new URL(filename, workerDirectory);
            if (assetVersion) workerURL.searchParams.set('v', assetVersion);
            return new Worker(workerURL);
        }
    };

    function labelExplorerControls() {
        var editor = mount.querySelector('.graphiql-query-editor');
        var runButton = mount.querySelector('.graphiql-execute-button');
        mount.querySelectorAll('.monaco-editor').forEach(function(codeEditor) {
            codeEditor.classList.add('code-block');
            codeEditor.setAttribute('tabindex', '0');
            codeEditor.setAttribute('aria-label', mount.dataset.editorLabel);
        });
        if (editor) editor.setAttribute('aria-label', mount.dataset.editorLabel);
        if (runButton) runButton.setAttribute('aria-label', mount.dataset.executeLabel);
        return Boolean(editor && runButton && mount.querySelector('.monaco-editor'));
    }

    function syncEditorToolVisibility() {
        mount.querySelectorAll('.graphiql-editor-tool').forEach(function(tool) {
            var hiddenByUs = hiddenEditorTools.has(tool);
            if (hiddenByUs) {
                tool.removeAttribute('aria-hidden');
                tool.removeAttribute('inert');
            }
            var bounds = tool.getBoundingClientRect();
            var offscreen = bounds.right <= 0 || bounds.left >= window.innerWidth || bounds.left < -window.innerWidth ||
                bounds.bottom <= 0 || bounds.top >= window.innerHeight || bounds.top < -window.innerHeight;
            if (offscreen) {
                if (tool.contains(document.activeElement)) document.activeElement.blur();
                tool.setAttribute('aria-hidden', 'true');
                tool.setAttribute('inert', '');
                hiddenEditorTools.add(tool);
                resizeObserver.unobserve(tool);
                return;
            }
            if (bounds.width === 0 || bounds.height === 0) {
                if (hiddenByUs) {
                    tool.setAttribute('aria-hidden', 'true');
                    tool.setAttribute('inert', '');
                    hiddenEditorTools.add(tool);
                }
                return;
            }
            tool.removeAttribute('aria-hidden');
            tool.removeAttribute('inert');
            hiddenEditorTools.delete(tool);
            resizeObserver.observe(tool);
        });
    }

    var syncPending = false;
    function scheduleSync() {
        if (syncPending) return;
        syncPending = true;
        window.requestAnimationFrame(function() {
            syncPending = false;
            labelExplorerControls();
            syncEditorToolVisibility();
            observeEditorTools();
            if (mount.querySelector('.monaco-editor')) window.__graphqlExplorerReady = true;
        });
    }

    var observedTools = new WeakSet();
    var hiddenEditorTools = new WeakSet();
    var toolObserver = new MutationObserver(scheduleSync);
    var resizeObserver = new ResizeObserver(scheduleSync);
    function observeEditorTools() {
        mount.querySelectorAll('.graphiql-editor-tool').forEach(function(tool) {
            if (observedTools.has(tool)) return;
            observedTools.add(tool);
            resizeObserver.observe(tool);
            toolObserver.observe(tool, { attributes: true, attributeFilter: ['class', 'style'] });
            if (tool.parentElement) toolObserver.observe(tool.parentElement, { attributes: true, attributeFilter: ['class', 'style'] });
        });
        toolObserver.observe(mount, { attributes: true, attributeFilter: ['class', 'style'] });
    }

    var treeObserver = new MutationObserver(scheduleSync);
    treeObserver.observe(mount, { childList: true, subtree: true });
    window.addEventListener('resize', scheduleSync);
    scheduleSync();
})();
