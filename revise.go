package main

import "errors"

// A revision edits the selected projection. Excluded blocks stay out of the
// new proposal and every remaining block needs a fresh decision.
func (p *project) revise(c command) error {
	if c.Choice == "" || c.Choice != p.Candidate {
		return errors.New("검토 후보가 변경되었습니다")
	}
	if err := p.validate(p.inputs); err != nil {
		return err
	}
	inputs := make([]change, 0, len(p.Review))
	found := false
	for _, d := range p.Review {
		text, err := d.selected()
		if err != nil {
			return err
		}
		if d.Path == c.Path {
			found = true
			replacement := normalize(d.Base, c.Text)
			if !valid(replacement) {
				return errors.New("수정할 코드의 형식과 크기를 확인하세요")
			}
			if text == replacement {
				return errors.New("후보와 다른 내용을 입력하세요")
			}
			text = replacement
		}
		inputs = append(inputs, change{Path: d.Path, Base: d.Base, Text: text})
	}
	if !found {
		return errors.New("현재 검토 중인 파일만 수정할 수 있습니다")
	}
	list := exactProposals(inputs)
	if len(list) == 0 {
		return errors.New("남은 변경이 없습니다. 원본을 유지하려면 폐기하세요")
	}
	p.remapHints(list)
	p.remapCodeThreads(list)
	p.Review = list
	p.Final = false
	p.refreshReview()
	p.record("직접 수정 · " + c.Path)
	return nil
}
