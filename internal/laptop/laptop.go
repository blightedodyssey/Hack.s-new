// Package laptop says how the computer is doing: the charger, the battery, the
// heat and the room on its disk. It also keeps it from falling asleep by itself.
// It only reads and never decides. What reads is in laptop_linux.go, so another
// system needs just that file.
package laptop

// Facts are what the system says now. Whatever it doesn't say is not Known.
type Facts struct {
	Battery bool // it has one. Without one it is always on the charger
	Charger bool
	Charge  int // percent of the battery, or -1 when that is not known
	Heat    int // degrees Celsius of the processor, or 0 when that is not known
	// Free is the room on the disk in bytes, or -1 when that is not known.
	Free int64
}
