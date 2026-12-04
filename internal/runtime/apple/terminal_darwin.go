package apple

import "golang.org/x/sys/unix"

func appleTermiosRequest() uint { return unix.TIOCGETA }
