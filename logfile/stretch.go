package logfile

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	mostPoints  = 3000 // Of one value, as many as a wide screen has.
	leastPoints = 200
	// Of all values together. With more, each has fewer points: about 50 MB of memory.
	mostPointsInAll = 3_000_000
	// Records can be a little out of order, so reading goes on for so long after the end.
	afterEnd = 10 * time.Second
	// And for so many values, because one of them can have a wrong time.
	valuesAfterEnd = 1000
)

// ErrOtherFile is for a file that is not the one that was looked at.
var ErrOtherFile = errors.New("This is another file than before. Choose it again")

func itoa(number int) string { return strconv.Itoa(number) }

// Series is one value in a stretch: from each time on, in seconds since the stretch's start, until the next.
type Series struct {
	Name   string
	Kind   string
	Times  []float64
	Values []float64 // A flag is 0 or 1. Not a number where the robot said so.
	Cut    bool      // It changed so often that only its start is here.
	last   float64   // The newest value, whether it is among the points or not.
	begun  bool
}

// Read gives every number and flag of a log from one moment to another. The file is the one that Look has seen.
func (found *Log) Read(from io.Reader, fromUs, toUs int64) (map[string]*Series, error) {
	counting := &countingReader{Reader: from}
	_, reader, err := begin(counting)
	if err != nil {
		return nil, err
	}
	series := map[string]*Series{}
	inAll, most, after := 0, mostPoints, 0
	stop := toUs + afterEnd.Microseconds()
	err = robotdata.ReadLog(reader, func(entry robotdata.Entry) bool {
		shown, copied := strings.CutPrefix(entry.Name, ntPrefix)
		return entry.Kind != schemaKind && !hidden(shown) && !(copied && found.direct[shown]) &&
			(!strings.HasPrefix(entry.Kind, "string") || strings.HasPrefix(entry.Kind, "struct"))
	}, func(entry robotdata.Entry, atUs int64, value any) {
		if atUs < 0 || atUs > found.LastUs {
			return // Look did not believe this time either.
		}
		if atUs > toUs {
			if after++; atUs > stop && after > valuesAfterEnd {
				counting.enough = true
			}
			return
		}
		after = 0
		entry.Name = strings.TrimPrefix(entry.Name, ntPrefix)
		var parts []robotdata.Part
		if data, isBytes := value.([]byte); isBytes && !robotdata.KnowsStruct(entry.Kind) {
			parts = found.structParts(entry.Name, entry.Kind, data)
		} else {
			parts = robotdata.PartsOf(entry, value)
		}
		for _, part := range parts {
			if part.Kind == "text" {
				continue
			}
			one := series[part.Name]
			if one == nil {
				if len(series) >= mostNames {
					continue
				}
				one = &Series{Name: part.Name, Kind: part.Kind}
				series[part.Name] = one
			}
			before := len(one.Times)
			one.add(math.Round(float64(max(atUs, fromUs)-fromUs)/1e3)/1e3, numberOf(part.Value), most)
			inAll += len(one.Times) - before
		}
		if inAll > mostPointsInAll && most > leastPoints {
			most, inAll = max(most/2, leastPoints), 0
			for _, one := range series {
				one.thin(most)
				inAll += len(one.Times)
			}
		}
	})
	if err != nil && len(series) == 0 {
		return nil, errors.New("The log is damaged before this place")
	}
	for name, one := range series {
		if one.close(); found.kindOf(name) == "" && len(found.Names) < mostNames {
			return nil, ErrOtherFile
		}
	}
	return series, nil
}

func (found *Log) kindOf(name string) string {
	low, high := 0, len(found.Names)
	for low < high {
		if middle := (low + high) / 2; robotdata.ByTopic(found.Names[middle].Name, name) < 0 {
			low = middle + 1
		} else {
			high = middle
		}
	}
	if low < len(found.Names) && found.Names[low].Name == name {
		return found.Names[low].Kind
	}
	return ""
}

func numberOf(value any) float64 {
	switch value := value.(type) {
	case bool:
		if value {
			return 1
		}
		return 0
	case float64:
		return value
	}
	return math.NaN()
}

func same(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }

func (series *Series) add(at, value float64, most int) {
	if series.Cut || series.begun && same(value, series.last) {
		return // It holds until it changes.
	}
	// What held at the start of the stretch is there as from its start.
	if last := len(series.Times) - 1; last == 0 && at == 0 {
		series.Values[0] = value
	} else {
		series.Times, series.Values = append(series.Times, at), append(series.Values, value)
	}
	series.last, series.begun = value, true
	if len(series.Times) >= 2*most {
		series.thin(most)
	}
}

// thin keeps of each stretch of time the first, the lowest, the highest and the last, so what a value reached stays.
func (series *Series) thin(most int) {
	count := len(series.Times)
	if count <= most {
		return
	}
	if series.Kind == "flag" {
		series.Times, series.Values, series.Cut = series.Times[:most], series.Values[:most], true
		return
	}
	stretches := float64(most / 4)
	from, length := series.Times[0], max(series.Times[count-1]-series.Times[0], 1e-9)
	kept := 0
	for i := 0; i < count; {
		stretch := math.Floor(stretches * (series.Times[i] - from) / length)
		end, low, high := i, i, i
		for ; end < count && math.Floor(stretches*(series.Times[end]-from)/length) == stretch; end++ {
			if value := series.Values[end]; value < series.Values[low] || math.IsNaN(series.Values[low]) {
				low = end
			}
			if value := series.Values[end]; value > series.Values[high] || math.IsNaN(series.Values[high]) {
				high = end
			}
		}
		before := -1
		for _, place := range [...]int{i, min(low, high), max(low, high), end - 1} {
			if place > before {
				// What is written here lies before what is still read.
				series.Times[kept], series.Values[kept] = series.Times[place], series.Values[place]
				kept++
				before = place
			}
		}
		i = end
	}
	series.Times, series.Values = series.Times[:kept], series.Values[:kept]
}

// close gives back the memory that growing took.
func (series *Series) close() {
	series.Times = append(make([]float64, 0, len(series.Times)), series.Times...)
	series.Values = append(make([]float64, 0, len(series.Values)), series.Values...)
}
