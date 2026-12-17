import http from 'k6/http';
import {check, sleep} from 'k6';
import exec from 'k6/execution';
import {Counter} from 'k6/metrics';
const write = __ENV.MODE === 'post';
const base = __ENV.LOCAL === '1' ? 'http://127.0.0.1:8080' : 'http://app:8080';
const ok = new Counter('valid_responses');
const vus = Number(__ENV.VUS || 4);
const count = Number(__ENV.COUNT || 100000);
export const options = {
  scenarios: { pins: write ?
    {executor:'shared-iterations', vus, iterations:count, maxDuration:'3h'} :
    {executor:'constant-vus', vus, duration:__ENV.DURATION || '60s'} },
  summaryTrendStats:['avg','med','p(95)','p(99)','max'],
  thresholds:{checks:['rate==1'],http_req_failed:['rate==0'],
    valid_responses:[write ? 'count=='+count : 'count>0']}
};
const words='лес город берег море поле дом сад закат рассвет облака'.split(' ');
function pin(i) {
  let x = i+1;
  function pick(n){ x=(Math.imul(x,1664525)+1013904223)>>>0;return Math.floor(x*n/4294967296); }
  const tags = new Set();
  const n=1+pick(5);
  while(tags.size<n) tags.add(words[pick(10)]+'-'+pick(50));
  const title='Фото из путешествия — '+words[pick(10)];
  return {name:title,image_url:'https://minio.local/perf/pin-'+String(i).padStart(6,'0')+'.jpg',
    description:i%10===0 ? null : (title+'. ').repeat(18).slice(0,50+pick(451)),
    tags:Array.from(tags).sort()};
}
export default function(){
  const i=exec.scenario.iterationInTest;
  const p=write ? pin(i) : null;
  const params={timeout:'10s',redirects:0,headers:{'Content-Type':'application/json','X-User-Id':String(1+i%100)}};
  const r=write ? http.post(base+'/pins',JSON.stringify(p),params) : http.get(base+'/pins?limit=20',params);
  let b;
  try { b=r.json(); } catch (_) {}
  const good=check(r,{'status and payload':()=>Boolean(b && (write ?
    r.status===201 && b.ID>0 && b.ImageURL===p.image_url && b.CreatorID===1+i%100 :
    r.status===200 && b.pins && b.pins.length===20 && b.has_next===true && b.pins.every(v=>v.ID>0 && v.DeletedAt===null)))});
  ok.add(good?1:0);
  if(!good && __ITER<3) console.error(i,r.status,String(r.body).slice(0,120));
  if(__ENV.PAUSE) sleep(Number(__ENV.PAUSE));
}
export function handleSummary(data){
  const m=data.metrics, sec=data.state.testRunDurationMs/1000;
  const result={seconds:sec,requests:m.http_reqs.values.count,
    valid:m.valid_responses.values.count,rps:m.http_reqs.values.rate,
    good_rps:m.valid_responses.values.count/sec,latency_ms:m.http_req_duration.values,
    failed:m.http_req_failed.values.rate,checks:m.checks.values};
  const txt=JSON.stringify(result,null,2)+'\n';
  return {stdout:txt,[__ENV.OUT]:txt};
}
