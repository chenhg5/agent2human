package cli

// commandTable declares every command. Help text and `a2h schema` are
// generated from these declarations; there is no other source.
func commandTable(a *App) []*Command {
	cmds := []*Command{
		versionCommand(a),
		schemaCommand(a),
		initCommand(),
		uiCommand(),
		helpCommand(a),
		digestCommand(),
		selfUpdateCommand(),
		serveCommand(),
	}
	cmds = append(cmds, remoteCommands()...)
	cmds = append(cmds, skillsCommands()...)
	cmds = append(cmds, uiControlCommands()...)
	cmds = append(cmds, policyCommands()...)
	cmds = append(cmds, catalogCommands()...)
	cmds = append(cmds, ruleEditCommands()...)
	cmds = append(cmds, packCommands()...)
	cmds = append(cmds, contactCommands()...)
	cmds = append(cmds, accountCommands()...)
	cmds = append(cmds, groupCommands()...)
	cmds = append(cmds, attributeCommands()...)
	cmds = append(cmds, sensitivityCommands()...)
	cmds = append(cmds, setupCommands()...)
	cmds = append(cmds, styleCommands()...)
	cmds = append(cmds, voiceCommands()...)
	cmds = append(cmds, formatCommands()...)
	cmds = append(cmds, messageCommands()...)
	cmds = append(cmds, relationshipCommands()...)
	cmds = append(cmds, briefCommands()...)
	cmds = append(cmds, draftCommands()...)
	cmds = append(cmds, judgeCommands()...)
	cmds = append(cmds, approvalCommands()...)
	cmds = append(cmds, reviewCommands()...)
	cmds = append(cmds, backupCommands()...)
	return append(cmds, draftRenderCommand())
}
