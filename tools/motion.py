"""Original procedural title sequence. Python, Pillow and imageio-ffmpeg."""
from PIL import Image, ImageDraw, ImageFont
from math import sin, cos, pi
from functools import lru_cache
import imageio_ffmpeg as ff
import subprocess

W,H=1280,720
ink='#080b15'
white='#f6f7ff'
mint='#75ffd6'
blue='#818bff'
muted='#a3afca'
@lru_cache(None)
def font(size,bold):
    return ImageFont.truetype('C:/Windows/Fonts/'+('arialbd' if bold else 'consola')+'.ttf',size)
def text(x,y,s,size,col=white,bold=False):
    draw.text((x,y),s,font=font(size,bold),fill=col,anchor='lm')
def ease(x):
    return 1-(1-max(0,min(1,x)))**4
def frame(t):
    global draw
    im=Image.new('RGB',(W,H),ink)
    draw=ImageDraw.Draw(im)
    for x in range(60,1250,32):
        for y in range(100,630,32):
            draw.point((x,y),'#36435a')
    scene=int(t/3)
    p=t%3
    accent=[mint,blue,'#ffb377',mint][scene]
    draw.line((64,87,1216,87),'#323b54')
    text(64,53,'PRISM    /    WINDOWS  x64',20,accent)
    text(1034,53,'V0.1    0'+str(scene+1)+' / 04',18)
    for i in range(45):
        a=i/44
        r=227-140*a+20*sin(t*2+a*3)
        theta=-pi/2+.24*sin(t*1.6)+a*(1.9+.9*sin(t))
        x=949+50*sin(3*a+t)
        y=355+35*cos(4*a+t)
        pts=[(x+r*cos(theta+k*2*pi/3),y+r*sin(theta+k*2*pi/3)) for k in range(3)]
        col=tuple(int(v*(.42+.58*(.5+.5*cos(i*.19+t*3)))) for v in (115+100*a,244-135*a,228+26*a))
        draw.line(pts+[pts[0]],col,3,joint='curve')
    title,sub,body,foot=[
        ('PRISM','Upscaling externe','Pour les jeux en mode fenêtré','01     CAPTURE    /    CALCUL    /    SORTIE'),
        ('1920 × 1200','vers 2880 × 1800','Filtre spatial et netteté locale','02     EXEMPLE DE FORMAT    /    16:10'),
        ('FSR 4.1','Mode expérimental','Mouvement estimé · profondeur fixe','03     SDK AMD OPTIONNEL    /    DX12'),
        ('À vous.','Ctrl + Alt + F11','Quitter avec Ctrl + Alt + F12','04     BENITOOW    /    GITHUB')][scene]
    for i,(s,y,sz,c,b) in enumerate([(title,272,155 if scene==0 else 96,white,True),(sub,394,48,accent,True),(body,465,25,muted,False)]):
        u=ease((p-i*.09)/.65)
        if u>0:text(64-760*(1-u),y,s,sz,c,b)
    text(64,641,foot,19,muted)
    text(968,641,'ILLUSTRATION  /  12 S',18,muted)
    draw.rectangle((64,678,1216,681),'#2d3349')
    draw.rectangle((64,678,64+t*96,681),accent)
    if p>2.65:
        x=int(W*ease((p-2.65)/.35))
        draw.rectangle((0,0,x,H),accent)
        draw.rectangle((0,0,max(0,x*2-W),H),ink)
    return im

cmd=[ff.get_ffmpeg_exe(),'-loglevel','error','-y','-f','rawvideo','-pix_fmt','rgb24','-s','1280x720','-r','30','-i','-','-c:v','libx264','-threads','2','-preset','veryfast','-crf','17','-pix_fmt','yuv420p','-movflags','+faststart','media/prism.mp4']
with subprocess.Popen(cmd,stdin=subprocess.PIPE) as proc:
    for n in range(360):
        im=frame(n/30)
        if n==48:im.save('media/cover.png')
        proc.stdin.write(im.tobytes())
    proc.stdin.close()
    if proc.wait():raise RuntimeError('ffmpeg')
