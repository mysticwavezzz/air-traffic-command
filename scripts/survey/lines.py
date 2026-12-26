# yellow paint map of an airport: how much yellower a pixel is than what is around it
import numpy as np,sys
from PIL import Image
from scipy import ndimage as nd
Image.MAX_IMAGE_PIXELS=None
for a in sys.argv[1:]:
    im=np.asarray(Image.open(a+'.png')).astype(np.float32)
    y=(im[...,0]+im[...,1])/2-im[...,2]
    bg=nd.uniform_filter(y,13); d=y-bg
    # line-like: best of 16 directions, mean along 15 px
    best=np.full(d.shape,-9e9,np.float32)
    for k in range(16):
        t=np.pi*k/16; n=17; ker=np.zeros((n,n),np.float32)
        for s in np.linspace(-8,8,33): ker[int(round(8+s*np.sin(t))),int(round(8+s*np.cos(t)))]=1
        ker/=ker.sum(); best=np.maximum(best,nd.convolve(d,ker))
    sat=y>70  # grass and paint blocks are not interesting
    v=np.clip(best*16,0,255).astype(np.uint8)
    Image.fromarray(v).save(a+'_l.png')
