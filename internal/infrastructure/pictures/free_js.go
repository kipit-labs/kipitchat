package pictures

// freeSpace, in the demo (cmd/kipitchat/demo_js.go), is plenty: its files are in the tab's memory.
var freeSpace = func(string) (uint64, error) { return 1 << 30, nil }
