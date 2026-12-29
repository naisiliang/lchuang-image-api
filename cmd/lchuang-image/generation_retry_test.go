package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGenerationRetryPolicy(t *testing.T) {
	for _,tc:=range []struct{name string; want int32; complete bool}{
		{"recover_on_third",3,true},{"exhausted",3,false},{"truncated_then_success",2,true},{"empty_then_success",2,true},{"auth_error",1,false},{"no_retry",1,false},
	} {
		t.Run(tc.name,func(t *testing.T){
			raw:=rc3Raw(t)
			var posts atomic.Int32
			srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
				n:=posts.Add(1)
				w.Header().Set("X-Request-ID",fmt.Sprintf("attempt-%d",n))
				switch tc.name {
				case "auth_error": w.WriteHeader(401);return
				case "exhausted","no_retry": w.WriteHeader(503);return
				case "recover_on_third": if n<3 {w.WriteHeader(502);return}
				case "truncated_then_success":
					if n==1 {w.Header().Set("Content-Length",fmt.Sprint(len(raw)+10));_,_=w.Write(raw);return}
				case "empty_then_success":
					if n==1 {_,_=w.Write([]byte(`{"data":[]}`));return}
				}
				_,_=w.Write(raw)
			}))
			defer srv.Close()
			root,b,c,r:=rootFixture(t,srv.URL+"/v1")
			dir,m,e:=createJob(root,filepath.Join(root,"out"),b,c,r,[]Spec{{Prompt:"retry fixture"}})
			if e!=nil {t.Fatal(e)}
			rep,e:=runJobPolicy(root,dir,b,c,r,false,false,tc.name!="no_retry")
			if posts.Load()!=tc.want || (e==nil)!=tc.complete || (rep.Completed==1)!=tc.complete || len(rep.Tasks)!=1 || len(rep.Tasks[0].Attempts)!=int(tc.want) {t.Fatalf("%+v %v posts=%d",rep,e,posts.Load())}
			if tc.name=="exhausted" && (!strings.Contains(e.Error(),"3 attempts") || !strings.Contains(e.Error(),"503")) {t.Fatal(e)}
			for i,a:=range rep.Tasks[0].Attempts {
				if a.Number!=i+1 || a.RequestID!=fmt.Sprintf("attempt-%d",i+1) {t.Fatal(a)}
			}
			if tc.name=="truncated_then_success" {
				p:=filepath.Join(attemptsDir(dir,m.Tasks[0].ID),"01",".response-partial")
				if _,e=os.Stat(p);e!=nil || !rep.Tasks[0].Attempts[0].OutcomeUnknown {t.Fatal("partial evidence lost",e)}
			}
			for _,recoverOnly:=range []bool{true,false} {
				_,_=runJob(root,dir,b,c,r,recoverOnly,false)
				if posts.Load()!=tc.want {t.Fatal("historical task resubmitted")}
			}
		})
	}
}

func TestGenerationRetryBatchAndCLI(t *testing.T) {
	raw:=rc3Raw(t)
	var posts atomic.Int32
	srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if n:=posts.Add(1);n==2 || n==3 {w.WriteHeader(503);return}
		_,_=w.Write(raw)
	}))
	defer srv.Close()
	root,b,c,r:=rootFixture(t,srv.URL+"/v1")
	dir,_,e:=createJob(root,filepath.Join(root,"out"),b,c,r,[]Spec{{Prompt:"first"},{Prompt:"second"},{Prompt:"third"}})
	if e!=nil {t.Fatal(e)}
	rep,e:=runJobPolicy(root,dir,b,c,r,false,false,true)
	if e!=nil || rep.Completed!=3 || posts.Load()!=5 {t.Fatal(rep,e,posts.Load())}
	for i,n:=range []int{1,3,1} {
		if len(rep.Tasks[i].Attempts)!=n {t.Fatal(rep.Tasks[i])}
	}
	// Verify public CLI enables retry by default rather than just the helper.
	posts.Store(1)
	if e=execute([]string{"run","--skill-dir",root,"--out-dir",filepath.Join(root,"cli"),"--prompt","public CLI"});e!=nil || posts.Load()!=4 {t.Fatal(e,posts.Load())}
	posts.Store(1)
	if e=execute([]string{"run","--skill-dir",root,"--out-dir",filepath.Join(root,"cli-no-retry"),"--prompt","single attempt","--no-retry"});e==nil || posts.Load()!=2 {t.Fatal(e,posts.Load())}
}
