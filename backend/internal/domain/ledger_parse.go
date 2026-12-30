package domain

import (
	"fmt"
	"strings"
)

// ParseDirection parses Chinese or English transaction direction labels.
func ParseDirection(raw string, defaultExpense bool) (Direction, error) {
	switch strings.ToLower(CleanText(raw)) {
	case "expense", "支出":
		return DirectionExpense, nil
	case "income", "收入":
		return DirectionIncome, nil
	case "":
		if defaultExpense {
			return DirectionExpense, nil
		}
		return "", fmt.Errorf("%w: direction 必须为 expense 或 income", ErrBadRequest)
	default:
		return "", fmt.Errorf("%w: 无效的收支类型 %q", ErrBadRequest, raw)
	}
}

// MatchCategory locates a category by exact emoji+name/name first, then by
// normalized emoji-stripped key, optionally restricting to a direction and
// preferring active categories over inactive ones.
func MatchCategory(list []Category, dir Direction, raw string, preferActive bool) (Category, bool) {
	cleaned := CleanText(raw)
	if cleaned == "" {
		return Category{}, false
	}
	matchExact := func(activeOnly bool) (Category, bool) {
		for _, c := range list {
			if dir != "" && c.Direction != dir {
				continue
			}
			if activeOnly && !c.IsActive {
				continue
			}
			if strings.EqualFold(c.Emoji+c.Name, cleaned) || strings.EqualFold(c.Name, cleaned) {
				return c, true
			}
		}
		return Category{}, false
	}
	matchNormalized := func(key string, activeOnly bool) (Category, bool) {
		for _, c := range list {
			if dir != "" && c.Direction != dir {
				continue
			}
			if activeOnly && !c.IsActive {
				continue
			}
			if NormalizeCategoryKey(c.Name) == key || NormalizeCategoryKey(c.Emoji+c.Name) == key {
				return c, true
			}
		}
		return Category{}, false
	}

	if preferActive {
		if found, ok := matchExact(true); ok {
			return found, true
		}
	}
	if found, ok := matchExact(false); ok {
		return found, true
	}

	key := NormalizeCategoryKey(cleaned)
	if key == "" {
		return Category{}, false
	}
	if preferActive {
		if found, ok := matchNormalized(key, true); ok {
			return found, true
		}
	}
	return matchNormalized(key, false)
}

// ParseOptionalForeign validates optional foreign amount/currency pairs.
func ParseOptionalForeign(amountRaw string, currencyRaw string, fallbackCurrency string) (*string, *string, error) {
	amtClean := CleanText(amountRaw)
	curClean := strings.ToUpper(CleanText(currencyRaw))
	if amtClean == "" {
		return nil, nil, nil
	}
	if curClean == "" {
		fb := strings.ToUpper(CleanText(fallbackCurrency))
		if fb != "" && fb != "CNY" {
			curClean = fb
		}
	}
	if curClean == "" {
		return nil, nil, fmt.Errorf("%w: 填写外币金额时必须指定外币币种", ErrBadRequest)
	}
	units, err := ParseForeignUnits(amtClean)
	if err != nil || units <= 0 {
		return nil, nil, fmt.Errorf("%w: 外币金额必须为大于 0 的数字（最多 4 位小数）", ErrBadRequest)
	}
	formatted := FormatForeignUnits(units)
	return &formatted, &curClean, nil
}
