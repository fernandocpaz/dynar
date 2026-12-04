package app

import (
 "context"
 "testing"
 "time"

 "github.com/fernandocpaz/dynar/internal/dynatrace"
 "github.com/fernandocpaz/dynar/internal/logs"
)

func TestTimeRangeUsesCompleteCacheAndSelectsExactSource(t *testing.T){
 now:=time.Now().UTC()
 queries:=0
 b:=NewBroker(Collector{Limit:10,MaxQueries:4,Query:func(context.Context,string,string,time.Time,time.Time,int)(dynatrace.Result,error){
  queries++;return dynatrace.Result{},nil
 }},"prod","demo-shop","example-production",time.Hour,time.Second,100)
 b.cacheStart=now.Add(-time.Hour);b.lastEnd=now;b.cacheComplete=true
 b.store.Add([]logs.Event{
  {Identity:"one",Timestamp:now.Add(-15*time.Minute),Service:"order",Pod:"order-1"},
  {Identity:"two",Timestamp:now.Add(-10*time.Minute),Service:"product",Pod:"product-1"},
  {Identity:"old",Timestamp:now.Add(-50*time.Minute),Service:"order",Pod:"order-1"},
 })
 result,err:=b.LoadTimeRange(context.Background(),nil,map[string]bool{"order":true},nil,now.Add(-30*time.Minute),now,false)
 if err!=nil||len(result.Events)!=1||result.Events[0].Pod!="order-1"||queries!=0{t.Fatalf("cache/select failed: %+v %v, queries=%d",result,err,queries)}
}
func TestTimeRangeFetchesOutsideBufferWithExactBounds(t *testing.T){
 now:=time.Now().UTC()
 from,to:=now.Add(-3*time.Hour),now.Add(-2*time.Hour)
 queries:=0
 b:=NewBroker(Collector{Limit:10,MaxQueries:4,Query:func(_ context.Context,ns,cluster string,start,end time.Time,limit int)(dynatrace.Result,error){
  queries++
  if ns!="demo-shop"||cluster!="example-production"||!start.Equal(from)||!end.Equal(to){t.Fatal("historical query bounds/scope lost")}
  return dynatrace.Result{Records:[]map[string]any{
   {"timestamp":from.Add(time.Minute).Format(time.RFC3339Nano),"k8s.workload.name":"order","k8s.pod.name":"order-1","content":"found"},
   {"timestamp":from.Add(time.Minute).Format(time.RFC3339Nano),"k8s.workload.name":"product","k8s.pod.name":"product-1","content":"other"},
  }},nil
 }},"prod","demo-shop","example-production",time.Hour,time.Second,100)
 result,err:=b.LoadTimeRange(context.Background(),nil,nil,map[string]bool{"order-1":true},from,to,false)
 if err!=nil||len(result.Events)!=1||queries!=1{t.Fatalf("historical query failed: %+v %v, queries=%d",result,err,queries)}
}

func TestTimeRangeQueriesOnlyMissingTailAndReloadBypassesCache(t *testing.T){
 now:=time.Now().UTC()
 from,to:=now.Add(-30*time.Minute),now.Add(2*time.Second)
 var queriedFrom time.Time
 b:=NewBroker(Collector{Limit:10,MaxQueries:4,Query:func(_ context.Context,_,_ string,start,end time.Time,_ int)(dynatrace.Result,error){
  queriedFrom=start
  return dynatrace.Result{},nil
 }},"prod","demo-shop","example-production",time.Hour,time.Second,100)
 b.cacheStart=now.Add(-time.Hour);b.lastEnd=now;b.cacheComplete=true
 b.store.Add([]logs.Event{{Identity:"cached",Timestamp:now.Add(-10*time.Minute),Service:"order",Pod:"order-1"}})
 r,err:=b.LoadTimeRange(context.Background(),nil,nil,nil,from,to,false)
 if err!=nil||len(r.Events)!=1||!queriedFrom.Equal(now.Add(-5*time.Minute)){t.Fatalf("missing tail not reused: %+v %v %s",r,err,queriedFrom)}
 _,err=b.LoadTimeRange(context.Background(),nil,nil,nil,from,to,true)
 if err!=nil||!queriedFrom.Equal(from){t.Fatal("reload should fetch complete interval")}
}
