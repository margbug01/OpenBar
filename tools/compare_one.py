import subprocess,re,sys,os,shutil,json
DVEXE=r'C:/Users/John/Desktop/degenview/target/release/build/degenview/ae974041300ab3a6/out/degenview-ae974041300ab3a6.exe'
WORK=r'C:/Users/John/Desktop/OpenBar/work'
DVROOT=r'C:/Users/John/Desktop/degenview'
TMP=r'C:/Users/John/AppData/Local/Temp/ob-one'
MF=DVROOT+r'\src\pine\corpus\manifest.json'
path=sys.argv[1]
slug=os.path.splitext(os.path.basename(path))[0]
# stage into DV cache and OB temp
dst=os.path.join(DVROOT,'.pine-corpus','indicator',slug+'.pine')
if os.path.normcase(os.path.abspath(path))!=os.path.normcase(os.path.abspath(dst)):
    shutil.copy(path,dst)
os.makedirs(TMP,exist_ok=True)
shutil.copy(path,os.path.join(TMP,slug+'.pine'))
# minimal manifest with this slug only
json.dump([{'slug':slug,'kind':'indicator','name':slug,'status':'fetched'}],open(MF,'w'),ensure_ascii=False)
def dv(n):
    env=dict(os.environ,PINE_CORPUS_REPORT='1',PINE_CORPUS_ONLY=slug,PINE_CORPUS_BARS=str(n))
    out=subprocess.run([DVEXE,'corpus_matches_expectations','--nocapture'],env=env,capture_output=True,text=True).stderr
    m=re.search(slug+r'\s+ok\s+warnings=\d+\s+plots=\S+\s+values=([0-9a-f]+)',out)
    return m.group(1) if m else out[-300:]
def ob(n):
    out=subprocess.run(['go','run','./cmd/pinecorpus','-bars',str(n),'-spacing','60',TMP],cwd=WORK,capture_output=True,text=True).stdout
    m=re.search(re.escape(slug)+r'\s+ok\s+values=([0-9a-f]+)',out)
    return m.group(1) if m else out[-300:]
n=int(sys.argv[2]) if len(sys.argv)>2 else 1000
dh,oh=dv(n),ob(n)
print(f'{slug} N={n}: dv={dh} ob={oh} -> {"MATCH" if dh==oh else "DIFF"}')
