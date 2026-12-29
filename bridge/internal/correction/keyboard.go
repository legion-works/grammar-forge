package correction

// keyPositions has the row and the column of each letter on a QWERTY keyboard. The column is in quarters of a key,
// because each row starts more to the right than the row above it.
var keyPositions = func() map[rune][2]int {
	positions := make(map[rune][2]int, 26)
	for row, keys := range []string{"qwertyuiop", "asdfghjkl", "zxcvbnm"} {
		for column, key := range keys {
			positions[key] = [2]int{row, 4*column + []int{0, 1, 3}[row]}
		}
	}
	return positions
}()

// IsNeighbourKey is true if the keys of two lowercase letters touch on a QWERTY keyboard, such as "t" and "y".
func IsNeighbourKey(a, b rune) bool {
	first, ok := keyPositions[a]
	second, okSecond := keyPositions[b]
	if !ok || !okSecond || a == b {
		return false
	}
	rows, columns := first[0]-second[0], first[1]-second[1]
	return max(rows, -rows) <= 1 && max(columns, -columns) <= 4
}

// isNeighbourKeySlip is true if the two lowercase words only have one different letter and its key touches the correct
// key, such as "evert" and "every". Words of three letters or fewer do not count, because too many of them are names.
func isNeighbourKeySlip(word, fix string) bool {
	if len(word) != len(fix) || len(word) < 4 {
		return false
	}
	first := 0
	for first < len(word) && word[first] == fix[first] {
		first++
	}
	return first < len(word) && word[first+1:] == fix[first+1:] && IsNeighbourKey(rune(word[first]), rune(fix[first]))
}
