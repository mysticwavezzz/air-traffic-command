import concurrent.futures,json,math,os,subprocess,sys
from PIL import Image
U='https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer/exportImage'; FOOT=60*6076.11549; FT=2.0; S=1200
R='/home/user/air-traffic-command/resources/atc/facilities/'
def job(a):
    f=json.load(open(R+a+'.json')); la,lo=f['ref_lat'],f['ref_lon']; kx=FOOT*math.cos(math.radians(la))
    X=[(n['lon']-lo)*kx for n in f['nodes']]; Y=[(n['lat']-la)*FOOT for n in f['nodes']]
    st=S*FT; i0,i1=math.floor((min(X)-500)/st),math.ceil((max(X)+500)/st); j0,j1=math.floor((min(Y)-500)/st),math.ceil((max(Y)+500)/st)
    return a,la,lo,kx,st,i0,i1,j0,j1
js=[job(a) for a in ('kric','korf','krdu')]
def get(t):
    a,la,lo,kx,st,i,j=t; p=f'img/{a}_{i}_{j}.png'
    for _ in range(8):
        try: Image.open(p).load(); return
        except Exception: pass
        b=f'{lo+i*st/kx},{la+j*st/FOOT},{lo+(i+1)*st/kx},{la+(j+1)*st/FOOT}'
        w=round(S/math.cos(math.radians(la)))
        subprocess.run(['curl','-s','-m','90','-o',p,f'{U}?bbox={b}&bboxSR=4326&imageSR=4326&size={w},{S}&bandIds=0,1,2&interpolation=RSP_CubicConvolution&format=png24&f=image'])
    print('failed',p)
ts=[(a,la,lo,kx,st,i,j) for a,la,lo,kx,st,i0,i1,j0,j1 in js for i in range(i0,i1) for j in range(j0,j1)]
print(len(ts))
with concurrent.futures.ThreadPoolExecutor(6) as e: list(e.map(get,ts))
for a,la,lo,kx,st,i0,i1,j0,j1 in js:
    m=Image.new('RGB',((i1-i0)*S,(j1-j0)*S))
    for i in range(i0,i1):
        for j in range(j0,j1):
            try: m.paste(Image.open(f'img/{a}_{i}_{j}.png').convert('RGB').resize((S,S),Image.LANCZOS),((i-i0)*S,(j1-1-j)*S))
            except Exception as e: print(a,i,j,e)
    m.save(f'{a}.png'); json.dump(dict(x0=i0*st,y1=j1*st,ft=FT),open(f'{a}.pos','w')); print(a,m.size)
