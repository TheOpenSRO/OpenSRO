package oldenv

import "testing"

func TestOldNamesFillOnlyWhatIsNotSet(t *testing.T) {
	env := map[string]string{"OPENSRO_MAX_PLAYERS": "300", "OPENSRO_EXP_RATIO": "200", "TRUESRO_EXP_RATIO": "", "OPENSRO_NOTE": "a=b", "PATH": "/bin"}
	var list []string
	for k, v := range env {
		list = append(list, k+"="+v)
	}
	n := adopt(list, func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		func(k, v string) error { env[k] = v; return nil })
	if n != 2 || env["TRUESRO_MAX_PLAYERS"] != "300" || env["TRUESRO_NOTE"] != "a=b" {
		t.Fatalf("took %d, env %v", n, env)
	}
	if env["TRUESRO_EXP_RATIO"] != "" {
		t.Fatal("a variable set by its new name, even to nothing, must win")
	}
}
