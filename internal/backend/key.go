package backend

type Key uint8

const (
	KeyNone Key = iota
	KeyEnter
	KeySpace
	KeyBackspace
	KeyDelete
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyHome
	KeyEnd
	KeySelectAll
	KeyCopy
	KeyCut
	KeyWordLeft
	KeyWordRight
	KeyDeleteWordLeft
	KeyDeleteWordRight
	KeyDeleteToStart
	KeyDeleteToEnd
)
