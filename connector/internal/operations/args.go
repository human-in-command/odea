package operations

func argStrings(args A, key string) []string {
	var out []string
	for _, value := range args.List(key) {
		if !value.IsNil() {
			out = append(out, value.String())
		}
	}
	return out
}

func argInts(args A, key string) []int64 {
	var out []int64
	for _, value := range args.List(key) {
		if number, ok := value.Int64(); ok {
			out = append(out, number)
		}
	}
	return out
}
