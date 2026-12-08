package main

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// EvalFormulaCents safely parses an arithmetic expression (supporting +, -, *, /, ×, ÷, parentheses, decimals)
// and returns the rounded value in integer cents.
func EvalFormulaCents(expr string) (int64, error) {
	clean := normalizeFormula(expr)
	if clean == "" {
		return 0, errors.New("算式不能为空")
	}
	p := &exprParser{s: clean}
	val, err := p.parseExpr()
	if err != nil {
		return 0, err
	}
	p.skipSpace()
	if p.pos != len(p.s) {
		return 0, errors.New("算式格式不正确")
	}
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, errors.New("算式结果无效")
	}
	if val < 0 {
		return 0, errors.New("金额不能为负数")
	}
	if val > 1e9 {
		return 0, errors.New("金额超出范围")
	}
	return int64(math.Round(val * 100)), nil
}

func normalizeFormula(expr string) string {
	r := strings.NewReplacer(
		"×", "*",
		"x", "*",
		"X", "*",
		"÷", "/",
		"（", "(",
		"）", ")",
		"＋", "+",
		"－", "-",
		"，", "",
		",", "",
		"¥", "",
		"￥", "",
		"元", "",
	)
	return strings.TrimSpace(r.Replace(expr))
}

type exprParser struct {
	s   string
	pos int
}

func (p *exprParser) skipSpace() {
	for p.pos < len(p.s) && unicode.IsSpace(rune(p.s[p.pos])) {
		p.pos++
	}
}

func (p *exprParser) parseExpr() (float64, error) {
	left, err := p.parseTerm()
	if err != nil {
		return 0, err
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.s) {
			break
		}
		op := p.s[p.pos]
		if op != '+' && op != '-' {
			break
		}
		p.pos++
		right, err := p.parseTerm()
		if err != nil {
			return 0, err
		}
		if op == '+' {
			left += right
		} else {
			left -= right
		}
	}
	return left, nil
}

func (p *exprParser) parseTerm() (float64, error) {
	left, err := p.parseUnary()
	if err != nil {
		return 0, err
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.s) {
			break
		}
		op := p.s[p.pos]
		if op != '*' && op != '/' {
			break
		}
		p.pos++
		right, err := p.parseUnary()
		if err != nil {
			return 0, err
		}
		if op == '*' {
			left *= right
		} else {
			if right == 0 {
				return 0, errors.New("除数不能为 0")
			}
			left /= right
		}
	}
	return left, nil
}

func (p *exprParser) parseUnary() (float64, error) {
	p.skipSpace()
	if p.pos < len(p.s) {
		switch p.s[p.pos] {
		case '+':
			p.pos++
			return p.parseUnary()
		case '-':
			p.pos++
			v, err := p.parseUnary()
			return -v, err
		}
	}
	return p.parsePrimary()
}

func (p *exprParser) parsePrimary() (float64, error) {
	p.skipSpace()
	if p.pos >= len(p.s) {
		return 0, errors.New("算式不完整")
	}
	if p.s[p.pos] == '(' {
		p.pos++
		v, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		p.skipSpace()
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, errors.New("缺少右括号")
		}
		p.pos++
		return v, nil
	}
	start := p.pos
	hasDot := false
	for p.pos < len(p.s) {
		ch := p.s[p.pos]
		if ch >= '0' && ch <= '9' {
			p.pos++
		} else if ch == '.' && !hasDot {
			hasDot = true
			p.pos++
		} else {
			break
		}
	}
	if start == p.pos {
		return 0, errors.New("算式包含无法识别的字符")
	}
	v, err := strconv.ParseFloat(p.s[start:p.pos], 64)
	if err != nil {
		return 0, errors.New("数字格式不正确")
	}
	return v, nil
}
