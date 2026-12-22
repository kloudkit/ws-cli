package cli

func Force(usage string) Flag { return Bool("force", usage) }

func Master(usage string) Flag { return String("master", "", usage) }
