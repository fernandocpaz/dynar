package app
import (
 "strings"
 "testing"
 "time"
)
func TestSplitPaneArgsUseExactWorkloadsAndPreserveSelection(t *testing.T){
 opts:=SharedOptions{Source:"qa",Namespace:"demo-shop",Cluster:"example-testing",Since:time.Hour,Refresh:10*time.Second,Search:"SQL timeout",Level:"ERROR"}
 got:=SplitPaneArgs([]string{"order","order-dashboard","product"},opts,"dynar.exe")
 if len(got)<40{t.Fatalf("expected three commands: %v",got)}
 joined:=strings.Join(got," | ")
 if strings.Count(joined,"--service-exact")!=3{t.Fatalf("missing exact-service child flag: %v",got)}
 if strings.Count(joined,"--no-update-check")!=3{t.Fatalf("duplicate update prompts: %v",got)}
 if strings.Count(joined,"split-pane")!=2{t.Fatalf("expected two splits: %v",got)}
 if !strings.Contains(joined,"--source | qa")||!strings.Contains(joined,"--cluster | example-testing"){t.Fatalf("missing source scope: %v",got)}
 if !strings.Contains(joined,"SQL timeout"){t.Fatalf("search lost: %v",got)}
}
func TestSplitPaneArgsEmptySelection(t *testing.T){
 if got:=SplitPaneArgs(nil,SharedOptions{},"dynar.exe");got!=nil{t.Fatalf("expected no panes: %v",got)}
}

func TestSharedFilterPassedIntoEveryPane(t *testing.T){
 opts:=SharedOptions{Namespace:"demo-shop",FilterFile:"C:/Temp/shared-filter.txt"}
 got:=SplitPaneArgs([]string{"order","product"},opts,"dynar.exe")
 joined:=strings.Join(got," ")
 if strings.Count(joined,"--filter-file")!=2{t.Fatalf("each pane must read same shared filter: %v",got)}
 if strings.Count(joined,"C:/Temp/shared-filter.txt")!=2{t.Fatalf("filter file mismatch: %v",got)}
}

func TestPaneLayoutFitsTerminal(t *testing.T) {
 for _,tc:=range []struct{ width,height,count,columns int }{
  {200,40,2,2},{90,50,2,1},{200,50,4,2},{300,30,3,3},{160,65,5,2},
 }{
  if got:=paneColumns(tc.count,tc.width,tc.height);got!=tc.columns{
   t.Errorf("%dx%d with %d panes: got %d columns, want %d",tc.width,tc.height,tc.count,got,tc.columns)
  }
 }
}

func TestFourPaneGridBuildsBothRows(t *testing.T) {
 args:=paneArgsForSize([]string{"a","b","c","d"},SharedOptions{},"dynar",true,200,50)
 var actions []string
 for i,arg:=range args {
  switch arg {
  case "split-pane","move-focus","--pod-exact": actions=append(actions,arg+" "+args[i+1])
  }
 }
 want:="--pod-exact a;split-pane -H;--pod-exact c;move-focus up;split-pane -V;--pod-exact b;move-focus down;split-pane -V;--pod-exact d"
 if got:=strings.Join(actions,";");got!=want{t.Fatalf("layout actions %s",got)}
}
