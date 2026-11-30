package main
import("fmt";"testing")
func BenchmarkMembershipInvestigation(b *testing.B){
 for _,size:=range []int{32,128}{b.Run(fmt.Sprint(size),func(b *testing.B){
  s:=Settings{SessionProviders:map[string]string{},BusSessions:map[string]string{},ChatBindings:map[string]string{}}
  ids:=make([]string,size)
  for i:=range ids {ids[i]=fmt.Sprintf("invented-%04d",i);s.SessionProviders[ids[i]]="codex";s.BusSessions[ids[i]]=fmt.Sprint("recipient-",i)}
  b.ReportAllocs();b.ResetTimer()
  for i:=0;i<b.N;i++ {for _,id:=range ids{if _,err:=logicalChatMembersFromSettings(s,id);err!=nil{b.Fatal(err)}}}
 })}
}
