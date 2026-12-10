package domain

const (
	SheetNameKey = "SheetName"
)

type Cell struct {
	RowLine uint32
	Ref     string // "eg, A, B, AA"
	Value   string
}

type Row struct {
	Err   error
	Line  uint32 // 1-based
	Cells []*Cell
}

type TableData struct {
	Rows []*Row
}
