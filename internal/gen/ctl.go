package gen

// Control requests and replies, one JSON object per line on gen-<pid>.ctl.

type Request struct {
	Op string `json:"op"` // "info" | "create" | "demote"

	// create
	Name string   `json:"name,omitempty"`
	Argv []string `json:"argv,omitempty"`
	Env  []string `json:"env,omitempty"`
	Dir  string   `json:"dir,omitempty"`
	Cols uint16   `json:"cols,omitempty"`
	Rows uint16   `json:"rows,omitempty"`
	Hold uint32   `json:"hold,omitempty"` // seconds the program waits for a first attach; 0 for none

	// demote
	SuccessorPID     int    `json:"successorPid,omitempty"`
	SuccessorVersion string `json:"successorVersion,omitempty"`
}

type Reply struct {
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	Retired   bool   `json:"retired,omitempty"`   // create refused: ask Successor
	Successor int    `json:"successor,omitempty"` // pid of the active generation
	Exists    bool   `json:"exists,omitempty"`    // create lost the publish race; attach instead
	Meta      *Meta  `json:"meta,omitempty"`      // info
}
