package cli

var (
	Force  = Bool("force", "Overwrite existing files")
	Master = String("master", "", "Master key, or the path to a file that holds it")
)
