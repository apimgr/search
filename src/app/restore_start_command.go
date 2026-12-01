package app

func restoreStartCommandLine(command string, commandErr error) string {
	if commandErr != nil {
		return ""
	}
	return serverCLITf("server_cli.maintenance.restore_start_command", "command", command)
}
