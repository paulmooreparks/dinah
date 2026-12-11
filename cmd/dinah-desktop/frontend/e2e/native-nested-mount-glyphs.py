"""Independent native post-update sampled glyph gate for identical fixture and viewport.
Usage: python native-nested-mount-glyphs.py RUN_DIR OUTPUT_DIR --local-reference PNG --rail-reference PNG
References are separately reviewed low-load text and readable static rail.
"""
from pathlib import Path
from PIL import Image,ImageDraw
from datetime import datetime
import argparse,json,sys,hashlib,base64
import numpy as np
parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument("run",type=Path)
parser.add_argument("output",type=Path)
parser.add_argument("--local-reference",required=True,type=Path,help="Reviewed low-load native preview with the exact invented peer marker")
parser.add_argument("--rail-reference",required=True,type=Path,help="Reviewed native preview with the unrelated readable rail heading")
parser.add_argument("--local-reference-rect",nargs=4,type=int,default=[1491,1308,1757,1331],metavar=("LEFT","TOP","RIGHT","BOTTOM"))
parser.add_argument("--rail-reference-rect",nargs=4,type=int,default=[3330,230,3485,280],metavar=("LEFT","TOP","RIGHT","BOTTOM"))
parser.add_argument("--rail-offset",nargs=2,type=int,default=[65,126],metavar=("X","Y"),help="Physical crop origin relative to the rail body")
args=parser.parse_args()
p=args.run;out=args.output;out.mkdir(parents=True,exist_ok=True)
textref=args.local_reference;railref=args.rail_reference
LOCAL=tuple(args.local_reference_rect);RAIL=tuple(args.rail_reference_rect)
marker='Invented ticking-work control.'
if Image.open(textref).size!=(3840,2079) or Image.open(railref).size!=(3840,2079):
 raise ValueError("References must use the matched native physical viewport (3840x2079)")
def read(f):return json.loads(f.read_text(encoding='utf-8-sig'))
def lines(f):return [json.loads(x) for x in f.read_text(encoding='utf-8-sig').splitlines() if x.strip()]
def epoch(u):return datetime.fromisoformat(u.replace('Z','+00:00')).timestamp()*1000
def mask(im):return np.asarray(im.convert('L'))<150
def refmask(f,b):return mask(Image.open(f).crop(b))
lr=refmask(textref,LOCAL);rr=refmask(railref,RAIL)
assert lr.sum()>100 and rr.sum()>100
def match(ref,im,x,y):
 h,w=ref.shape;target=mask(im.crop((x-3,y-3,x+w+3,y+h+3)))
 best={'f1':0.,'recall':0.,'precision':0.,'offset':[0,0]}
 for dy in range(7):
  for dx in range(7):
   m=target[dy:dy+h,dx:dx+w];hit=int((ref&m).sum());re=hit/int(ref.sum());pr=hit/max(int(m.sum()),1);f=2*re*pr/max(re+pr,1e-9)
   if f>best['f1']:best={'f1':f,'recall':re,'precision':pr,'offset':[dx-3,dy-3]}
 best['readable']=best['f1']>=.85 and best['recall']>=.85 and best['precision']>=.80
 return best
cfg=read(p/'fixture-config.json');front=cfg['front'];encoded=front.split('item-',1)[1];logical=json.loads(base64.urlsafe_b64decode(encoded+'='*((-len(encoded))%4)))[-1]
peer=[e for e in lines(p/'peer-events.jsonl') if e.get('nativeId')==logical];prompt=next(e for e in peer if e['kind']=='request:session/prompt');complete=[e for e in peer if e['kind']=='response' and epoch(e['utc'])>=epoch(prompt['utc'])][-1]
tool=next(e for e in peer if e['kind']=='tool_call_update' and epoch(e['utc'])>=epoch(prompt['utc']))
end=epoch(complete['utc']);begin=epoch(prompt['utc'])
tele=read(p/'preview/visual-telemetry.json');origin=tele['timeOrigin'];delivered=[{**m,'utcMs':origin+m['at']} for m in tele['marks'] if m.get('kind')=='bridge-delivery']
engine=lines(p/'engine-events.jsonl');seq=[int(e['seq']) for e in engine if 'seq' in e];pageSeq=[int(e['seq']) for e in delivered if e.get('seq') is not None]
contiguous=lambda seq:seq==list(range(seq[0],seq[-1]+1)) if seq else False
turn=[e for e in delivered if e['name']=='agent:turn' and e['utcMs']>=begin]
eligible=[];excluded=[]
for f in read(p/'capture-receipt.json'):
 pre=read(p/'preview'/f['PreSnapshot']);post=read(p/'preview'/f['PostSnapshot'])
 v=pre.get('Value') or {};z=post.get('Value') or {};l=(v.get('views') or {}).get('local');l2=(z.get('views') or {}).get('local');r=(v.get('views') or {}).get('rail');r2=(z.get('views') or {}).get('rail')
 a=epoch(f['Result']['CallStartUTC']);b=epoch(f['Result']['CompletionUTC'])
 phase=v.get('phase');reason=None
 if f['Result'].get('Error') or f['Result']['HResult']!='00000000':reason='capture failed'
 elif not l:reason='marker not in pre snapshot'
 elif l!=l2:reason='marker changed across snapshot bracket'
 elif l['text']!=marker or not l['inside'] or l['visibility']!='visible' or l['owner']!=front:reason='wrong owner or outside visible clip'
 elif v['viewport']!=z['viewport'] or v['topology']!=z['topology']:reason='viewport or topology changed'
 elif not r or not r2 or r!=r2 or r.get('shown')!='visible' or r.get('title')!='Notifications':reason='rail not stable and visible'
 elif epoch(pre['CompletionUTC'])>a+1 or epoch(post['CallStartUTC'])<b-1:reason='snapshot bracket does not enclose capture'
 elif v['viewport']!={'dpr':1.25,'height':1663,'width':3072}:reason='physical viewport differs from reviewed reference'
 if reason:
  excluded.append({'file':f['File'],'phase':phase,'startUTC':f['Result']['CallStartUTC'],'endUTC':f['Result']['CompletionUTC'],'reason':reason});continue
 im=Image.open(p/'preview'/f['File']);assert im.size==(3840,2079),im.size
 box=l['box'];sc=v['viewport']['dpr'];x,y=round(box['left']*sc),round(box['top']*sc)
 rw,rh=lr.shape[1],lr.shape[0]
 if abs((box['right']-box['left'])*sc-rw)>2 or abs((box['bottom']-box['top'])*sc-rh)>2:
  excluded.append({'file':f['File'],'phase':phase,'reason':'marker dimensions differ from reference','box':box});continue
 rb=r['body'];rx=round(rb['left']*sc)+args.rail_offset[0];ry=round(rb['top']*sc)+args.rail_offset[1]
 local=match(lr,im,x,y);rail=match(rr,im,rx,ry)
 entry={'file':f['File'],'phase':phase,'postPhase':z.get('phase'),'startUTC':f['Result']['CallStartUTC'],'endUTC':f['Result']['CompletionUTC'],'startMs':a,'endMs':b,'relativeToPeerCompletionMs':[a-end,b-end],'owner':l['owner'],'boxCSS':box,'markerBoxPhysical':[x,y,x+rw,y+rh],'railBoxPhysical':[rx,ry,rx+rr.shape[1],ry+rr.shape[0]],'scrollClip':l['scrollClip'],'scrollTop':l['scrollTop'],'preAt':v['at'],'postAt':z['at'],'localGlyph':local,'railGlyph':rail,'pass':local['readable'] and rail['readable']}
 eligible.append(entry)
if not eligible:
 (out/'native-glyph-gate.json').write_text(json.dumps({'outcome':'INCONCLUSIVE no eligible captures','excluded':excluded},indent=2))
 print('INCONCLUSIVE no eligible captures');sys.exit(2)
eligible.sort(key=lambda r:r['startMs'])
after=[r for r in eligible if r['startMs']>=end];during=[r for r in eligible if r['endMs']<=end];crossing=[r for r in eligible if r not in after and r not in during]
bad=[r for r in eligible if not r['pass']]
gaps=[max(0,b['startMs']-a['endMs']) for a,b in zip(eligible,eligible[1:])]
firstbad=next((r for r in eligible if not r['pass']),None);lastgood=next((r for r in reversed(eligible) if r['pass'] and (firstbad is None or r['startMs']<firstbad['startMs'])),None)
coverage={'eligible':len(eligible),'excluded':len(excluded),'during':len(during),'after':len(after),'crossing':len(crossing),'postDurationMs':after[-1]['endMs']-end if after else 0,'maxUnobservedBetweenCallsMs':max(gaps,default=None),'maxCaptureCallMs':max(r['endMs']-r['startMs'] for r in eligible)}
result={'run':str(p),'marker':marker,'expectedOwner':front,'providerNativeId':logical,'prompt':prompt,'toolCompletion':tool,'peerCompletion':complete,'engineSequenceContiguous':contiguous(seq),'pageSequenceContiguous':contiguous(pageSeq),'engineSequenceBounds':[seq[0],seq[-1]],'pageSequenceBounds':[pageSeq[0],pageSeq[-1]],'pageTurnReceipts':turn,'pageOverflow':tele.get('overflow'),'refs':{'local':str(textref),'localSha256':hashlib.sha256(textref.read_bytes()).hexdigest(),'localMaskPixels':int(lr.sum()),'localRect':LOCAL,'rail':str(railref),'railSha256':hashlib.sha256(railref.read_bytes()).hexdigest(),'railMaskPixels':int(rr.sum()),'railRect':RAIL,'railOffset':args.rail_offset},'coverage':coverage,'firstBad':firstbad,'lastGoodBeforeFirstBad':lastgood,'localReadable':sum(r['localGlyph']['readable'] for r in eligible),'railReadable':sum(r['railGlyph']['readable'] for r in eligible),'bothReadable':sum(r['pass'] for r in eligible),'postLocalReadable':sum(r['localGlyph']['readable'] for r in after),'postRailReadable':sum(r['railGlyph']['readable'] for r in after),'postBothReadable':sum(r['pass'] for r in after),'all':eligible,'excluded':excluded}
result['byPhase']={phase:{'eligible':len(rows),'localReadable':sum(r['localGlyph']['readable'] for r in rows),'railReadable':sum(r['railGlyph']['readable'] for r in rows),'bothReadable':sum(r['pass'] for r in rows)} for phase in sorted({r['phase'] for r in eligible}) for rows in [[r for r in eligible if r['phase']==phase]]}
if bad:result['outcome']='FAIL sampled loss of expected glyph'
elif tele.get('overflow') or not contiguous(seq) or not contiguous(pageSeq) or not turn:
 result['outcome']='INCONCLUSIVE incomplete event receipt; admitted pixels sampled clean'
elif len(during)<3 or len(after)<10 or coverage['postDurationMs']<5000:result['outcome']='INCONCLUSIVE insufficient admitted update/settle coverage'
else:result['outcome']='SAMPLED CLEAN; unsampled intervals and DWM remain unverified'
(out/'native-glyph-gate.json').write_text(json.dumps(result,indent=2))
# A small, independent visual contact sheet of the reference and key admitted samples.
selected=list({r['file']:r for r in [eligible[0],*([lastgood] if lastgood else []),*([firstbad] if firstbad else []),*after[:2],eligible[-1]]}.values())
sheet=Image.new('RGB',(680,(len(selected)+1)*105),'#efefef');draw=ImageDraw.Draw(sheet)
draw.text((5,2),'Independent readable references',fill='black')
sheet.paste(Image.open(textref).crop(LOCAL).resize((532,46)),(5,22));sheet.paste(Image.open(railref).crop(RAIL).resize((155,50)),(540,20))
for j,r in enumerate(selected,1):
 im=Image.open(p/'preview'/r['file']);y=j*105
 draw.text((5,y+2),f"{r['file']} {r['phase']} local={r['localGlyph']['f1']:.3f} rail={r['railGlyph']['f1']:.3f} completion delta={r['relativeToPeerCompletionMs'][0]:.0f}ms",fill='black')
 sheet.paste(im.crop(r['markerBoxPhysical']).resize((532,46)),(5,y+22));sheet.paste(im.crop(r['railBoxPhysical']),(540,y+20))
sheet.save(out/'native-glyph-gate-contact.png')
print(p.name,result['outcome'],coverage,'local/rail/both',result['localReadable'],result['railReadable'],result['bothReadable'],'post',result['postLocalReadable'],result['postRailReadable'],result['postBothReadable'],'lastgood',None if not lastgood else lastgood['file'],'firstbad',None if not firstbad else firstbad['file'],'seq',result['engineSequenceContiguous'],result['pageSequenceContiguous'],flush=True)
sys.exit(1 if bad else 2 if result['outcome'].startswith('INCONCLUSIVE') else 0)
