package stats

import "fmt"

type Bytes uint64

var byteUnits = [...]string{"B", "kB", "MB", "GB", "TB", "PB", "EB"}

func (b Bytes) String() string {
	value := float64(b)
	unit := 0
	for value >= 1000 && unit < len(byteUnits)-1 {
		value /= 1000
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", uint64(b))
	}
	return fmt.Sprintf("%.1f %s", value, byteUnits[unit])
}
