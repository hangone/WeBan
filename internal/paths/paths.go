package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

const AppName = "WeBan"

var (
	BaseDir                 string
	BundleDir               string
	AppDir                  string
	UsedFallback            bool
	ConfigPath              string
	LogsDir                 string
	AnswerDir               string
	AnswerPath              string
	RootAnswerPath          string
	BundleAnswerPath        string
	ConfigExampleCandidates []string
)

func Join(elem ...string) string { return filepath.Join(elem...) }

func Init() error {
	BaseDir = programDir()
	BundleDir = BaseDir
	data := os.Getenv("WB_DATA_DIR")
	if data = trim(data); data != "" {
		AppDir = abs(data)
		UsedFallback = false
	} else if writable(BaseDir) {
		AppDir = BaseDir
		UsedFallback = false
	} else {
		AppDir = userDataDir()
		UsedFallback = true
		if !writable(AppDir) {
			return errUnwritable(AppDir)
		}
	}
	ConfigPath = filepath.Join(AppDir, "config.toml")
	LogsDir = filepath.Join(AppDir, "logs")
	AnswerDir = filepath.Join(AppDir, "answer")
	AnswerPath = filepath.Join(AnswerDir, "answer.json")
	RootAnswerPath = filepath.Join(AppDir, "answer.json")
	BundleAnswerPath = filepath.Join(BundleDir, "answer", "answer.json")
	ConfigExampleCandidates = []string{
		filepath.Join(BundleDir, "config.example.toml"),
		filepath.Join(BaseDir, "config.example.toml"),
	}
	return nil
}

func ReadFirstExisting(list []string) string {
	for _, path := range list {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		return string(b)
	}
	return ""
}

func looksLikeApp(dir string) bool {
	for _, name := range []string{"go.mod", "config.example.toml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

func programDir() string {
	exe, err := os.Executable()
	exeDir := ""
	if err == nil {
		if resolved, e := filepath.EvalSymlinks(exe); e == nil {
			exe = resolved
		}
		exeDir = filepath.Dir(exe)
		if looksLikeApp(exeDir) {
			return exeDir
		}
	}
	if cwd, e := os.Getwd(); e == nil && looksLikeApp(cwd) {
		return cwd
	}
	if exeDir != "" {
		return exeDir
	}
	cwd, _ := os.Getwd()
	return cwd
}

func writable(path string) bool {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(path, ".wbw")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

func userDataDir() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		root := os.Getenv("LOCALAPPDATA")
		if root == "" {
			root = home
		}
		return filepath.Join(root, AppName)
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", AppName)
	default:
		root := os.Getenv("XDG_DATA_HOME")
		if root == "" {
			root = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(root, "weban")
	}
}

func abs(path string) string {
	if p, err := filepath.Abs(path); err == nil {
		return p
	}
	return path
}

func trim(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t' || s[j-1] == '\n' || s[j-1] == '\r') {
		j--
	}
	return s[i:j]
}

type unwritableError struct{ dir string }

func (e *unwritableError) Error() string {
	return "程序目录与用户数据目录均不可写（" + e.dir + "），请用 --data-dir 指定可写目录"
}

func errUnwritable(dir string) error { return &unwritableError{dir: dir} }
