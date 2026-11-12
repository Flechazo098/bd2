package main

import (
	"context"
	"fmt"
	"slices"

	"bd2server/internal/client/plugin"
	"bd2server/internal/common/taskgraph"
)

func (t task) checkCSharp(projects []string) error {
	registry, err := plugin.Load(t.root)
	if err != nil {
		return err
	}
	files := map[string]string{}
	var allowed []string
	for _, project := range registry.Projects(t.root) {
		files[project.Name] = project.File
		allowed = append(allowed, project.Name)
	}
	if len(projects) == 0 {
		projects = allowed
	}
	var tasks []taskgraph.Task
	var targets []string
	seen := map[string]bool{}
	for _, project := range projects {
		if !slices.Contains(allowed, project) {
			return fmt.Errorf("unknown C# project %q", project)
		}
		if seen[project] {
			continue
		}
		seen[project] = true
		file := files[project]
		build, format := "csharp:build:"+project, "csharp:style:"+project
		tasks = append(tasks,
			taskgraph.Task{Name: build, Run: func(context.Context) error {
				_, err := t.sdkCommand(t.root, nil, false, "build", file, "-c", "Release", "-t:Rebuild", "--nologo", "-warnaserror")
				return err
			}},
			taskgraph.Task{Name: format, DependsOn: []string{build}, Run: func(context.Context) error {
				_, err := t.sdkCommand(t.root, map[string]string{"Configuration": "Release"}, false, "format", "style", file, "--verify-no-changes", "--severity", "info", "--no-restore")
				return err
			}})
		targets = append(targets, format)
	}
	tasks = append(tasks, taskgraph.Task{Name: "check-csharp", DependsOn: targets})
	return t.execute("check-csharp", tasks...)
}
