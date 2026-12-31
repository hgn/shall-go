// Package skills holds the skill about writing requirements that comes with shall. The files
// follow the layout of Agent Skills, so they are embedded from here.
package skills

import _ "embed"

// Rules are the rules for writing and reviewing requirements, which shall skill prints.
//
//go:embed shall-writing/rules.md
var Rules string

// SkillFile is the SKILL.md that shall skill install writes into a project.
//
//go:embed shall-writing/SKILL.md
var SkillFile string
