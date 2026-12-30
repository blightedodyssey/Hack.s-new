package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

const timeLayout = "2006-01-02 15:04:05"

// Rates holds garage pricing in cents.
type Rates struct {
	HourlyCents     int
	DailyCapCents   int
	GraceMinutes    int
	LostTicketCents int
}

// DefaultRates returns the standard garage schedule.
func DefaultRates() Rates {
	return Rates{
		HourlyCents:     300,
		DailyCapCents:   2000,
		GraceMinutes:    15,
		LostTicketCents: 3500,
	}
}

// Stay describes one vehicle's visit to the garage.
type Stay struct {
	Plate      string
	In         time.Time
	Out        time.Time
	LostTicket bool
}

// Summary aggregates charges across a batch of stays.
type Summary struct {
	Stays      int
	Free       int
	Capped     int
	TotalCents int
}

// Charge returns the fee in cents for a single stay.
func Charge(s Stay, r Rates) (int, error) {
	if s.LostTicket {
		return r.LostTicketCents, nil
	}
	if s.Out.Before(s.In) {
		return 0, fmt.Errorf("plate %s: exit before entry", s.Plate)
	}
	dur := s.Out.Sub(s.In)
	if dur <= time.Duration(r.GraceMinutes)*time.Minute {
		return 0, nil
	}
	return regularFee(dur, r), nil
}

func regularFee(dur time.Duration, r Rates) int {
	fullDays := int(dur / (24 * time.Hour))
	rem := dur % (24 * time.Hour)
	remHours := startedHours(rem)
	remFee := remHours * r.HourlyCents
	if r.DailyCapCents > 0 && remFee > r.DailyCapCents {
		remFee = r.DailyCapCents
	}
	dayFee := 24 * r.HourlyCents
	if r.DailyCapCents > 0 && dayFee > r.DailyCapCents {
		dayFee = r.DailyCapCents
	}
	return fullDays*dayFee + remFee
}

func startedHours(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	hours := int(d / time.Hour)
	if d%time.Hour != 0 {
		hours++
	}
	return hours
}

// Summarize totals all stays under the given rates.
func Summarize(stays []Stay, r Rates) (Summary, error) {
	var out Summary
	for _, s := range stays {
		fee, err := Charge(s, r)
		if err != nil {
			return Summary{}, err
		}
		out.Stays++
		out.TotalCents += fee
		if fee == 0 {
			out.Free++
			continue
		}
		if !s.LostTicket && r.DailyCapCents > 0 && fee >= r.DailyCapCents {
			out.Capped++
		}
	}
	return out, nil
}

// ParseStays reads CSV records with columns: plate,in,out,lost.
func ParseStays(r io.Reader) ([]Stay, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil {
		return nil, err
	}
	if len(header) != 4 || strings.TrimSpace(header[0]) != "plate" {
		return nil, errors.New("expected header: plate,in,out,lost")
	}
	var stays []Stay
	for line := 2; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return stays, nil
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		in, err := time.Parse(timeLayout, strings.TrimSpace(rec[1]))
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid entry time: %w", line, err)
		}
		out, err := time.Parse(timeLayout, strings.TrimSpace(rec[2]))
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid exit time: %w", line, err)
		}
		lost, err := strconv.ParseBool(strings.TrimSpace(rec[3]))
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid lost flag: %w", line, err)
		}
		stays = append(stays, Stay{
			Plate:      strings.TrimSpace(rec[0]),
			In:         in,
			Out:        out,
			LostTicket: lost,
		})
	}
}

// FormatCents formats an integer cent amount as dollars.
func FormatCents(cents int) string {
	return fmt.Sprintf("$%d.%02d", cents/100, cents%100)
}
