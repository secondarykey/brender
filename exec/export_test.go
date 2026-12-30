package exec

var ExportCreateToolPythonFile = createToolPythonFile

var ExportParseScene = parseScene

func (b *Blender) ExportCreateArguments() []string { return b.createArguments() }
