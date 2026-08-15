package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

//go:embed skills/agentload/SKILL.md
var agentSkill []byte

// runSkillCLI prints the embedded agent skill, or installs it as
// DIR/agentload/SKILL.md with an atomic replace.
func runSkillCLI(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("agentload --skill", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dir := fs.String("dir", "", "skills directory to install into, e.g. ~/.claude/skills")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "--skill accepts only --dir DIR")
		return 2
	}
	if *dir == "" {
		_, _ = out.Write(agentSkill)
		return 0
	}
	path, err := installSkill(*dir)
	if err != nil {
		fmt.Fprintln(errOut, "cannot install skill:", err)
		return 1
	}
	fmt.Fprintln(out, path)
	return 0
}

func installSkill(dir string) (string, error) {
	target := filepath.Join(dir, "agentload")
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(target, ".SKILL.md.*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(agentSkill); err == nil {
		err = tmp.Chmod(0o644)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	path := filepath.Join(target, "SKILL.md")
	return path, os.Rename(tmp.Name(), path)
}
