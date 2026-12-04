package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/apimgr/search/src/backup"
	"github.com/apimgr/search/src/config"
	"github.com/apimgr/search/src/database"
	"github.com/apimgr/search/src/security"
)

func maintenanceBackupConfig(load func() (*config.ServerConfig, error)) (*config.ServerConfig, error) {
	cfg, err := load()
	if err != nil {
		return nil, fmt.Errorf("load configuration for backup: %w", err)
	}
	if cfg == nil {
		return nil, fmt.Errorf("load configuration for backup: initialization returned no configuration")
	}
	return cfg, nil
}

type maintenanceBackupOptions struct {
	Filename    string
	IncludeSSL  bool
	IncludeData bool
}

func parseMaintenanceBackupOptions(args []string) (maintenanceBackupOptions, error) {
	var options maintenanceBackupOptions
	for _, arg := range args {
		switch arg {
		case "--include-ssl":
			options.IncludeSSL = true
		case "--include-data":
			options.IncludeData = true
		default:
			if strings.HasPrefix(arg, "-") {
				return options, errors.New(serverCLITf("server_cli.maintenance.backup_unknown_option", "option", arg))
			}
			if options.Filename != "" {
				return options, errors.New(serverCLIText("server_cli.maintenance.backup_one_filename"))
			}
			options.Filename = arg
		}
	}
	return options, nil
}

func runMaintenanceBackupTest(filename string) error {
	cfg, err := config.InitializeServerConfig()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	mgr := backup.NewManager()
	limits, err := backup.RestoreLimitsFromConfig(cfg.Server.Restore)
	if err != nil {
		return fmt.Errorf("resolve restore limits: %w", err)
	}
	mgr.SetRestoreLimits(limits)
	paths, err := maintenanceBackupTestTargets(mgr, config.GetBackupDir(), filename)
	if err != nil {
		return err
	}
	password, err := maintenanceBackupTestPassword(paths, backupPasswordFromEnvironment(), func() string {
		return readBackupPassword(serverCLIText("server_cli.maintenance.backup_test_password_prompt"))
	})
	if err != nil {
		return err
	}
	var failures []error
	for _, archive := range verifyMaintenanceBackupArchives(mgr, paths, password) {
		fmt.Println(filepath.Base(archive.Path))
		if archive.Err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", filepath.Base(archive.Path), archive.Err))
			continue
		}
		result := archive.Result
		if result == nil {
			failures = append(failures, fmt.Errorf("%s: %s", filepath.Base(archive.Path), serverCLIText("server_cli.maintenance.backup_test_no_results")))
			continue
		}
		checks := []struct {
			name string
			pass bool
		}{
			{serverCLIText("server_cli.maintenance.backup_check_file_exists"), result.FileExists},
			{serverCLIText("server_cli.maintenance.backup_check_size"), result.SizeValid},
			{serverCLIText("server_cli.maintenance.backup_check_manifest"), result.ManifestValid},
			{serverCLIText("server_cli.maintenance.backup_check_checksum"), result.ChecksumValid},
			{serverCLIText("server_cli.maintenance.backup_check_content"), result.ContentValid},
			{serverCLIText("server_cli.maintenance.backup_check_database"), result.DatabaseValid},
			{serverCLIText("server_cli.maintenance.backup_check_decryption"), result.DecryptValid},
			{serverCLIText("server_cli.maintenance.backup_check_incremental_base"), result.BaseValid},
		}
		for _, check := range checks {
			status := serverCLIText("server_cli.maintenance.backup_check_failed")
			if check.pass {
				status = serverCLIText("server_cli.maintenance.backup_check_ok")
			}
			fmt.Printf("  %s: %s\n", check.name, status)
		}
		if !result.AllPassed {
			failures = append(failures, fmt.Errorf("%s: %s: %s", filepath.Base(archive.Path), serverCLIText("server_cli.maintenance.backup_test_checks_failed"), strings.Join(result.Errors, "; ")))
			continue
		}
		pgpChecked, err := verifyBackupPGPKeypair(archive.Path, password)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", filepath.Base(archive.Path), err))
			continue
		}
		if pgpChecked {
			fmt.Println(serverCLIText("server_cli.maintenance.backup_check_pgp_keypair_ok"))
		} else {
			fmt.Println(serverCLIText("server_cli.maintenance.backup_check_pgp_keypair_missing"))
		}
	}
	return errors.Join(failures...)
}

type maintenanceBackupArchiveResult struct {
	Path   string
	Result *backup.VerificationResult
	Err    error
}

func verifyMaintenanceBackupArchives(mgr *backup.Manager, paths []string, password string) []maintenanceBackupArchiveResult {
	results := make([]maintenanceBackupArchiveResult, 0, len(paths))
	for _, path := range paths {
		mgr.SetPassword("")
		if backup.IsEncrypted(path) {
			mgr.SetPassword(password)
		}
		result, err := mgr.VerifyBackup(path)
		if err == nil && result == nil {
			err = errors.New(serverCLIText("server_cli.maintenance.backup_test_no_results"))
		}
		if err == nil && backup.IsEncrypted(path) && !result.DecryptValid {
			result.Errors = []string{"password_mismatch"}
		}
		results = append(results, maintenanceBackupArchiveResult{Path: path, Result: result, Err: err})
	}
	return results
}

func maintenanceBackupTestPassword(paths []string, environmentPassword string, prompt func() string) (string, error) {
	needsPassword := false
	for _, path := range paths {
		needsPassword = needsPassword || backup.IsEncrypted(path)
	}
	if !needsPassword {
		return "", nil
	}
	if environmentPassword != "" {
		return environmentPassword, nil
	}
	if prompt != nil {
		if password := prompt(); password != "" {
			return password, nil
		}
	}
	return "", errors.New(serverCLIText("server_cli.maintenance.backup_test_password_terminal_required"))
}

func maintenanceBackupTestTargets(mgr *backup.Manager, backupDir, filename string) ([]string, error) {
	if filename != "" {
		if filepath.IsAbs(filename) {
			return []string{filename}, nil
		}
		return []string{filepath.Join(backupDir, filename)}, nil
	}
	full, err := latestBackup(mgr)
	if err != nil {
		return nil, err
	}
	paths := []string{full}
	for _, slot := range []string{config.InternalName + "-daily", config.InternalName + "-hourly"} {
		for _, suffix := range []string{".tar.gz", ".tar.gz.enc"} {
			path := filepath.Join(backupDir, slot+suffix)
			info, statErr := os.Stat(path)
			if statErr == nil && info.Mode().IsRegular() {
				paths = append(paths, path)
			} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
				return nil, fmt.Errorf("inspect backup test target %s: %w", filepath.Base(path), statErr)
			}
		}
	}
	return paths, nil
}

func backupPasswordFromEnvironment() string {
	return os.Getenv("SEARCH_BACKUP_PASSWORD")
}

func latestBackup(mgr *backup.Manager) (string, error) {
	return mgr.NewestFullBackupPath()
}

func backupRestoreVersionMismatches(mgr *backup.Manager, path, currentVersion string) ([]string, error) {
	metadata, err := mgr.GetMetadata(path)
	if err != nil {
		return nil, fmt.Errorf("read backup application version: %w", err)
	}
	versions := []string{metadata.AppVersion}
	if metadata.Type == "incremental" {
		if metadata.BaseBackup == "" || filepath.Base(metadata.BaseBackup) != metadata.BaseBackup {
			return nil, errors.New("incremental backup has an invalid base filename")
		}
		baseMetadata, err := mgr.GetMetadata(filepath.Join(filepath.Dir(path), metadata.BaseBackup))
		if err != nil {
			return nil, fmt.Errorf("read base backup application version: %w", err)
		}
		versions = append(versions, baseMetadata.AppVersion)
	}
	mismatches := make([]string, 0, len(versions))
	for _, version := range versions {
		if version == "" || currentVersion == "" || version == currentVersion {
			continue
		}
		alreadyReported := false
		for _, previous := range mismatches {
			if previous == version {
				alreadyReported = true
				break
			}
		}
		if !alreadyReported {
			mismatches = append(mismatches, version)
		}
	}
	return mismatches, nil
}

func remoteRestoreKeyMaterialMismatches(ctx context.Context, liveDB *database.DB, liveSecrets []database.AppSecret, archivedSecretsJSON []byte, stagedConfigDir string) ([]string, error) {
	var archivedSecrets []database.AppSecret
	if err := json.Unmarshal(archivedSecretsJSON, &archivedSecrets); err != nil {
		return nil, fmt.Errorf("decode archived app secrets: %w", err)
	}
	archivedValues := make(map[string]string, len(archivedSecrets))
	for _, secret := range archivedSecrets {
		archivedValues[secret.Name] = secret.Value
	}
	liveValues := make(map[string]string, len(liveSecrets))
	for _, secret := range liveSecrets {
		liveValues[secret.Name] = secret.Value
	}
	mismatches := make([]string, 0, 2)
	if liveInstallationSecret := liveValues[database.SecretInstallation]; liveInstallationSecret != "" {
		archivedInstallationSecret := archivedValues[database.SecretInstallation]
		if archivedInstallationSecret == "" || subtle.ConstantTimeCompare([]byte(liveInstallationSecret), []byte(archivedInstallationSecret)) != 1 {
			mismatches = append(mismatches, "installation_secret")
		}
	}

	table := database.ServerTableName(liveDB, "pgp_keypair")
	var liveFingerprint string
	err := liveDB.QueryRow(ctx, fmt.Sprintf("SELECT fingerprint FROM %s WHERE revoked = 0 ORDER BY id DESC LIMIT 1", table)).Scan(&liveFingerprint)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("read live PGP fingerprint: %w", err)
	}
	if liveFingerprint != "" {
		publicKeyPath := filepath.Join(stagedConfigDir, "security", security.PGPPublicKeyFilename)
		publicKey, readErr := os.ReadFile(publicKeyPath)
		if errors.Is(readErr, os.ErrNotExist) {
			mismatches = append(mismatches, "pgp.fingerprint")
		} else if readErr != nil {
			return nil, fmt.Errorf("read archived PGP public key: %w", readErr)
		} else {
			archivedFingerprint, fingerprintErr := security.KeyFingerprint(string(publicKey))
			if fingerprintErr != nil {
				return nil, fmt.Errorf("fingerprint archived PGP public key: %w", fingerprintErr)
			}
			if archivedFingerprint != liveFingerprint {
				mismatches = append(mismatches, "pgp.fingerprint")
			}
		}
	}
	return mismatches, nil
}

func verifyBackupPGPKeypair(backupPath, password string) (bool, error) {
	mgr := backup.NewManager()
	if password != "" {
		mgr.SetPassword(password)
	}
	metadata, err := mgr.GetMetadata(backupPath)
	if err != nil {
		return false, fmt.Errorf("read backup manifest for PGP key check: %w", err)
	}
	if metadata.Type == "incremental" {
		if metadata.BaseBackup == "" || filepath.Base(metadata.BaseBackup) != metadata.BaseBackup {
			return false, fmt.Errorf("incremental backup has an invalid base name")
		}
		backupPath = filepath.Join(filepath.Dir(backupPath), metadata.BaseBackup)
	}
	archive, err := readBackupArchive(backupPath, password)
	if err != nil {
		return false, fmt.Errorf("read backup contents for PGP key check: %w", err)
	}
	baseDir := filepath.Join(os.TempDir(), config.ProjectOrg)
	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		return false, fmt.Errorf("create private backup-test directory: %w", err)
	}
	workDir, err := os.MkdirTemp(baseDir, config.InternalName+"-backup-test-")
	if err != nil {
		return false, fmt.Errorf("create private backup-test directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(workDir); err != nil {
			slog.Warn("failed to remove backup test directory", "error", err)
		}
	}()
	if err := extractBackupPGPFiles(archive, workDir); err != nil {
		return false, err
	}
	privatePath := filepath.Join(workDir, "config", "security", security.PGPEncryptedPrivateKeyFilename)
	publicPath := filepath.Join(workDir, "config", "security", security.PGPPublicKeyFilename)
	_, privateErr := os.Stat(privatePath)
	_, publicErr := os.Stat(publicPath)
	if os.IsNotExist(privateErr) && os.IsNotExist(publicErr) {
		return false, nil
	}
	if privateErr != nil || publicErr != nil {
		return false, fmt.Errorf("backup contains an incomplete PGP keypair")
	}
	publicBytes, err := os.ReadFile(publicPath)
	if err != nil {
		return false, fmt.Errorf("read backed-up PGP public key: %w", err)
	}
	privateBytes, err := os.ReadFile(privatePath)
	if err != nil {
		return false, fmt.Errorf("read backed-up PGP private key: %w", err)
	}
	dataDir := filepath.Join(workDir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return false, fmt.Errorf("prepare backup database: %w", err)
	}
	databasePath := filepath.Join(dataDir, "server.db")
	if _, err := os.Stat(databasePath); os.IsNotExist(err) {
		alternate := filepath.Join(workDir, "database", "server.db")
		if _, altErr := os.Stat(alternate); altErr != nil {
			return false, fmt.Errorf("backup PGP keypair has no server database containing installation_secret")
		}
		data, readErr := os.ReadFile(alternate)
		if readErr != nil {
			return false, fmt.Errorf("read backed-up server database: %w", readErr)
		}
		if err := os.WriteFile(databasePath, data, 0o600); err != nil {
			return false, fmt.Errorf("stage backed-up server database: %w", err)
		}
	}
	dm, err := database.NewDatabaseManager(&database.DatabaseConfig{Driver: "sqlite", DataDir: dataDir, MaxOpen: 2, MaxIdle: 1, Lifetime: 60})
	if err != nil {
		return false, fmt.Errorf("open backed-up server database: %w", err)
	}
	secret, secretErr := database.GetSecret(context.Background(), dm.ServerDB(), database.SecretInstallation)
	closeErr := dm.Close()
	if secretErr != nil {
		return false, fmt.Errorf("read installation_secret from backed-up server database: %w", secretErr)
	}
	if closeErr != nil {
		return false, fmt.Errorf("close backed-up server database: %w", closeErr)
	}
	privateKey, err := security.UnlockPrivateKey(string(privateBytes), secret.Value)
	if err != nil {
		return false, fmt.Errorf("decrypt backed-up PGP private key: %w", err)
	}
	publicFingerprint, err := security.KeyFingerprint(string(publicBytes))
	if err != nil {
		return false, fmt.Errorf("parse backed-up PGP public key: %w", err)
	}
	privateArmor, err := security.ArmorPrivateKey(privateKey)
	if err != nil {
		return false, fmt.Errorf("armor backed-up PGP private key: %w", err)
	}
	privateFingerprint, err := security.KeyFingerprint(privateArmor)
	if err != nil {
		return false, fmt.Errorf("parse backed-up PGP private key: %w", err)
	}
	if privateFingerprint != publicFingerprint {
		return false, fmt.Errorf("backed-up PGP public and private key fingerprints do not match")
	}
	return true, nil
}

func readBackupArchive(path, password string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if backup.IsEncrypted(path) {
		return backup.DecryptBackup(data, password)
	}
	return data, nil
}

func extractBackupPGPFiles(data []byte, workDir string) error {
	gzReader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("open backup archive: %w", err)
	}
	defer func() {
		if err := gzReader.Close(); err != nil {
			slog.Warn("failed to close backup test gzip reader", "error", err)
		}
	}()
	tarReader := tar.NewReader(gzReader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read backup archive: %w", err)
		}
		name := filepath.ToSlash(filepath.Clean(header.Name))
		isPGPKey := name == "config/security/"+security.PGPEncryptedPrivateKeyFilename || name == "config/security/"+security.PGPPublicKeyFilename
		isDataDB := strings.HasPrefix(name, "data/") && filepath.Base(name) == "server.db"
		isDatabaseDB := name == "database/server.db"
		if (!isPGPKey && !isDataDB && !isDatabaseDB) || header.Typeflag != tar.TypeReg {
			continue
		}
		targetName := name
		if isDataDB {
			targetName = "data/server.db"
		}
		target := filepath.Join(workDir, filepath.FromSlash(targetName))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return fmt.Errorf("create backup-test path: %w", err)
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return fmt.Errorf("create extracted backup file: %w", err)
		}
		_, copyErr := io.Copy(file, tarReader)
		closeErr := file.Close()
		if copyErr != nil {
			return fmt.Errorf("extract backup file: %w", copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close extracted backup file: %w", closeErr)
		}
	}
}
