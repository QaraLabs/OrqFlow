package orqcontract

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func ValidateDurationExpression(raw string) error {
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "${") && strings.HasSuffix(value, "}") {
		if strings.TrimSpace(value[2:len(value)-1]) != "" {
			return nil
		}
		return fmt.Errorf("duration variable path is required")
	}
	_, err := ParseDuration(value)
	return err
}

func ParseDuration(value string) (time.Duration, error) {
	if duration, err := time.ParseDuration(value); err == nil {
		return duration, nil
	}
	if !strings.HasPrefix(value, "P") {
		return 0, fmt.Errorf("invalid duration %q", value)
	}
	value = value[1:]
	inTime := false
	total := time.Duration(0)
	start := 0
	for index := 0; index < len(value); index++ {
		if value[index] == 'T' {
			inTime, start = true, index+1
			continue
		}
		unit := value[index]
		if unit != 'D' && unit != 'H' && unit != 'M' && unit != 'S' {
			continue
		}
		number, err := strconv.ParseFloat(value[start:index], 64)
		if err != nil || number < 0 {
			return 0, fmt.Errorf("invalid ISO-8601 duration %q", "P"+value)
		}
		var multiplier time.Duration
		switch unit {
		case 'D':
			multiplier = 24 * time.Hour
		case 'H':
			multiplier = time.Hour
		case 'M':
			if !inTime {
				return 0, fmt.Errorf("calendar months are not supported in duration %q", "P"+value)
			}
			multiplier = time.Minute
		case 'S':
			multiplier = time.Second
		}
		total += time.Duration(number * float64(multiplier))
		start = index + 1
	}
	if total == 0 || start != len(value) {
		return 0, fmt.Errorf("invalid ISO-8601 duration %q", "P"+value)
	}
	return total, nil
}
