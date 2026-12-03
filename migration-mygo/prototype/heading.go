package main

func readerBlockFontSize(kind string, base float32) float32 {
	if len(kind) == 2 && kind[0] == 'h' && kind[1] >= '1' && kind[1] <= '6' {
		return base * [...]float32{1.8, 1.55, 1.35, 1.2, 1.1, 1.0}[kind[1]-'1']
	}
	return base
}
