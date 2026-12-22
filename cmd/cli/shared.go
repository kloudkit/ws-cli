package cli

var (
	Force  = Bool("force", "Overwrite existing files").Letter("f")
	Master = String("master", "", "Master key, or the path to a file that holds it")
)
