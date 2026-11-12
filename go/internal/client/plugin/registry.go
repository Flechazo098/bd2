package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bd2server/internal/common/util"
)

// RegistryFile lists every client plugin project. Adding a plugin only needs
// an entry here and its version in versions.json.
const RegistryFile = "plugins/registry.json"

type Definition struct {
	ID            string   `json:"id"`
	ProjectPath   string   `json:"project"`
	Framework     string   `json:"framework"`
	FileName      string   `json:"file"`
	VersionKey    string   `json:"version_key,omitempty"`
	UsesGameSdk   bool     `json:"game_sdk,omitempty"`
	SharedRuntime bool     `json:"shared_runtime,omitempty"`
	Dependencies  []string `json:"dependencies,omitempty"`
}

// Tool is a C# project that is checked with the plugins but never shipped
// and never an input of the plugin build.
type Tool struct {
	ProjectPath string `json:"project"`
}

type Registry struct {
	Plugins []Definition `json:"plugins"`
	Tools   []Tool       `json:"tools"`
}

// Load reads and validates the plugin registry below the repository root.
func Load(root string) (Registry, error) {
	var registry Registry
	path := filepath.Join(root, filepath.FromSlash(RegistryFile))
	raw, err := os.ReadFile(path)
	if err != nil {
		return registry, fmt.Errorf("clientplugin: read registry: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&registry); err != nil {
		return registry, fmt.Errorf("clientplugin: %s: %w", path, err)
	}
	if decoder.More() {
		return registry, fmt.Errorf("clientplugin: %s must contain exactly one JSON object", path)
	}
	if err := registry.validate(); err != nil {
		return registry, err
	}
	return registry, nil
}

func (r Registry) validate() error {
	if len(r.Plugins) == 0 {
		return errors.New("clientplugin: registry lists no plugins")
	}
	byID := make(map[string]Definition, len(r.Plugins))
	outputs, projects, versionKeys := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, d := range r.Plugins {
		if err := validateName(d.FileName); err != nil {
			return err
		}
		if d.ID == "" || d.Framework == "" || !validProject(d.ProjectPath) {
			return fmt.Errorf("clientplugin: invalid project definition %q", d.ID)
		}
		_, duplicate := byID[d.ID]
		if duplicate || outputs[strings.ToLower(d.FileName)] || projects[d.Name()] || d.VersionKey != "" && versionKeys[d.VersionKey] {
			return fmt.Errorf("clientplugin: duplicate plugin definition %s", d.ID)
		}
		byID[d.ID], outputs[strings.ToLower(d.FileName)], projects[d.Name()], versionKeys[d.VersionKey] = d, true, true, true
	}
	for _, tool := range r.Tools {
		name := Definition{ProjectPath: tool.ProjectPath}.Name()
		if !validProject(tool.ProjectPath) || projects[name] || name == "GameSdk" {
			return fmt.Errorf("clientplugin: invalid tool project %q", tool.ProjectPath)
		}
		projects[name] = true
	}
	visited, visiting := map[string]bool{}, map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if visiting[id] {
			return fmt.Errorf("clientplugin: cyclic dependency at %s", id)
		}
		if visited[id] {
			return nil
		}
		d, ok := byID[id]
		if !ok {
			return fmt.Errorf("clientplugin: unknown dependency %s", id)
		}
		visiting[id] = true
		for _, dependency := range d.Dependencies {
			if err := visit(dependency); err != nil {
				return err
			}
		}
		visiting[id], visited[id] = false, true
		return nil
	}
	for _, d := range r.Plugins {
		if err := visit(d.ID); err != nil {
			return err
		}
	}
	return nil
}

func validProject(project string) bool {
	clean := filepath.Clean(filepath.FromSlash(project))
	return project != "" && strings.EqualFold(filepath.Ext(clean), ".csproj") && !filepath.IsAbs(clean) &&
		clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator)) && strings.Contains(filepath.ToSlash(clean), "/")
}

// Project is one C# project the repository checks.
type Project struct{ Name, File string }

// Projects lists every C# project in check order: the shared SDK, the tools,
// then the plugins.
func (r Registry) Projects(root string) []Project {
	projects := []Project{{"GameSdk", filepath.Join(root, "plugins", "GameSdk", "GameSdk.csproj")}}
	for _, tool := range r.Tools {
		projects = append(projects, Project{Definition{ProjectPath: tool.ProjectPath}.Name(), filepath.Join(root, "plugins", filepath.FromSlash(tool.ProjectPath))})
	}
	for _, d := range r.Plugins {
		projects = append(projects, Project{d.Name(), d.ProjectFile(root)})
	}
	return projects
}

func (d Definition) Name() string {
	return strings.TrimSuffix(filepath.Base(d.ProjectPath), filepath.Ext(d.ProjectPath))
}

func (d Definition) ProjectFile(root string) string {
	return filepath.Join(root, "plugins", filepath.FromSlash(d.ProjectPath))
}

func (d Definition) Output(root string) string {
	return filepath.Join(filepath.Dir(d.ProjectFile(root)), "bin", "Release", d.Framework, d.FileName)
}

func (d Definition) dependencyProjects(definitions []Definition) map[string]bool {
	projects := map[string]bool{d.Name(): true}
	var visit func(Definition)
	visit = func(current Definition) {
		for _, id := range current.Dependencies {
			for _, dependency := range definitions {
				if dependency.ID == id && !projects[dependency.Name()] {
					projects[dependency.Name()] = true
					visit(dependency)
				}
			}
		}
	}
	visit(d)
	return projects
}

func verifyDependencyOutputs(root string, definitions []Definition) error {
	for _, d := range definitions {
		projects := d.dependencyProjects(definitions)
		for _, dependency := range definitions {
			if !dependency.SharedRuntime || d.ID == dependency.ID || !projects[dependency.Name()] {
				continue
			}
			canonical, err := util.SHA256File(dependency.Output(root))
			if err != nil {
				return err
			}
			copied, err := util.SHA256File(filepath.Join(filepath.Dir(d.Output(root)), dependency.FileName))
			if err != nil {
				return err
			}
			if canonical != copied {
				return fmt.Errorf("clientplugin: %s uses a different %s", d.Name(), dependency.FileName)
			}
		}
	}
	return nil
}

type Artifact struct {
	ID, Name, Source, VersionKey, Version, SHA256 string
}

type Set []Artifact

// Development lists the plugin outputs built from the repository at root.
func Development(root string) (Set, error) {
	registry, err := Load(root)
	if err != nil {
		return nil, err
	}
	return registry.Development(root), nil
}

func (r Registry) Development(root string) Set {
	set := make(Set, 0, len(r.Plugins))
	for _, d := range r.Plugins {
		set = append(set, Artifact{ID: d.ID, Name: d.FileName, Source: d.Output(root), VersionKey: d.VersionKey})
	}
	return set
}

func (set Set) Sources() ([]string, error) {
	if len(set) == 0 {
		return nil, errors.New("clientplugin: plugin set contains no files")
	}
	sources := make([]string, 0, len(set))
	seen := map[string]bool{}
	for _, artifact := range set {
		if err := validateName(artifact.Name); err != nil {
			return nil, err
		}
		if filepath.Base(artifact.Source) != artifact.Name {
			return nil, fmt.Errorf("clientplugin: source name differs from %s", artifact.Name)
		}
		key := strings.ToLower(artifact.Name)
		if seen[key] {
			return nil, fmt.Errorf("clientplugin: duplicate plugin %s", artifact.Name)
		}
		seen[key] = true
		sum, err := util.SHA256File(artifact.Source)
		if err != nil {
			return nil, fmt.Errorf("clientplugin: read %s: %w", artifact.Name, err)
		}
		if artifact.SHA256 != "" && artifact.SHA256 != sum {
			return nil, fmt.Errorf("stored plugin %s failed verification", artifact.Name)
		}
		sources = append(sources, artifact.Source)
	}
	return sources, nil
}

const StoreFile = "plugins.json"

type Store struct {
	Version string       `json:"version"`
	Files   []StoredFile `json:"files"`
}

type StoredFile struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	SHA256  string `json:"sha256"`
}

func ReadStore(directory string) (Store, error) {
	var store Store
	raw, err := os.ReadFile(filepath.Join(directory, "plugins", StoreFile))
	if err != nil {
		return store, err
	}
	return store, json.Unmarshal(raw, &store)
}

func Packaged(directory string) (Set, error) {
	store, err := ReadStore(directory)
	if err != nil {
		return nil, fmt.Errorf("clientplugin: read packaged plugins: %w", err)
	}
	set := make(Set, 0, len(store.Files))
	for _, f := range store.Files {
		if err := validateName(f.Name); err != nil {
			return nil, err
		}
		if len(f.SHA256) != 64 {
			return nil, fmt.Errorf("clientplugin: missing SHA-256 for %s", f.Name)
		}
		set = append(set, Artifact{ID: f.ID, Name: f.Name, Source: filepath.Join(directory, "plugins", f.Name), Version: f.Version, SHA256: f.SHA256})
	}
	if _, err := set.Sources(); err != nil {
		return nil, err
	}
	return set, nil
}
