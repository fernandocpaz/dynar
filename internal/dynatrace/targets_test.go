package dynatrace

import (
 "strings"
 "testing"
)
func TestScopedLogsDQL(t *testing.T){
 dql:=scopedLogsDQL("demo-shop","example-production",100,[]string{"order"},nil)
 for _,fragment:=range []string{"k8s.namespace.name == \"demo-shop\"","k8s.cluster.name == \"example-production\"","k8s.workload.name == \"order\"","startsWith(k8s.pod.name, \"order-\")","span_id","limit 100"}{
  if !strings.Contains(dql,fragment){t.Fatalf("missing %q in %s",fragment,dql)}
 }
 pod:=scopedLogsDQL("demo-shop","",100,[]string{"ignored"},[]string{"order-1"})
 if !strings.Contains(pod,"k8s.pod.name == \"order-1\"")||strings.Contains(pod,"\"ignored\""){t.Fatal("exact pod selection not preserved")}
 if targetPredicate(nil,[]string{"workload-unknown"})!=""{t.Fatal("synthetic pod names must fall back to namespace query")}
}
