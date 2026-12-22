package cli

func Force(usage string) Flag { return Bool("force", usage).Letter("f") }

func Master(usage string) Flag { return String("master", "", usage) }
