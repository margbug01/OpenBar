import subprocess, re, sys, os
DVEXE=r'C:/Users/John/Desktop/degenview/target/release/build/degenview/ae974041300ab3a6/out/degenview-ae974041300ab3a6.exe'
WORK=r'C:/Users/John/Desktop/OpenBar/work'
TMP=r'C:/Users/John/AppData/Local/Temp/ob-one'
SLUG=sys.argv[1] if len(sys.argv)>1 else 'iflsDTir'
KIND=sys.argv[2] if len(sys.argv)>2 else 'indicator'
PINE=r'C:/Users/John/Desktop/degenview/.pine-corpus/%s/%s.pine'%(KIND,SLUG)
os.makedirs(TMP,exist_ok=True)
import shutil
shutil.copy(PINE, os.path.join(TMP,SLUG+'.pine'))

def dv_hash(n):
    env=dict(os.environ, PINE_CORPUS_REPORT='1', PINE_CORPUS_ONLY=SLUG, PINE_CORPUS_BARS=str(n))
    out=subprocess.run([DVEXE,'corpus_matches_expectations','--nocapture'],env=env,capture_output=True,text=True).stderr
    m=re.search(re.escape(SLUG)+r'\s+ok\s+warnings=\d+\s+plots=\S+\s+values=([0-9a-f]+)',out)
    return m.group(1) if m else None

def ob_hash(n):
    out=subprocess.run(['go','run','./cmd/pinecorpus','-bars',str(n),'-spacing','60',TMP],cwd=WORK,capture_output=True,text=True).stdout
    m=re.search(re.escape(SLUG)+r'\s+ok\s+values=([0-9a-f]+)',out)
    return m.group(1) if m else None

lo,hi=1,1000
dlo,olo=dv_hash(lo),ob_hash(lo)
dhi,ohi=dv_hash(hi),ob_hash(hi)
print(f'{SLUG}: N=1   dv={dlo} ob={olo}')
print(f'{SLUG}: N=1000 dv={dhi} ob={ohi}')
if dlo!=olo:
    print('DIFF at bar 0'); sys.exit(0)
if dhi==ohi:
    print('MATCH at all bars'); sys.exit(0)
while hi-lo>1:
    mid=(lo+hi)//2
    h1,h2=dv_hash(mid),ob_hash(mid)
    tag='same' if h1==h2 else 'DIFF'
    print(f'  N={mid}: dv={h1} ob={h2} -> {tag}')
    if h1==h2: lo=mid
    else: hi=mid
print(f'FIRST DIFF: bar index {hi-1} (0-based); same through bar {lo-1}')
