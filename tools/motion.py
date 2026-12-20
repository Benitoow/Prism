"""Prism ident. Run from repository root with Pillow, NumPy and imageio-ffmpeg."""
from functools import lru_cache
from math import cos, sin, pi, exp
from pathlib import Path
import subprocess
import sys
import wave

import imageio_ffmpeg
import numpy as np
from PIL import Image, ImageDraw, ImageFont

W, H, FPS, SECONDS = 1920, 1080, 60, 7
BG, INK, ICE = (9, 10, 13), (246, 248, 252), (138, 187, 255)
OUT = Path("media")
TEMP = Path("build/motion")
FF = imageio_ffmpeg.get_ffmpeg_exe()


def mix(a, b, x):
    return tuple(round(i + (j-i)*x) for i, j in zip(a, b))


def smooth(t, start, end):
    u = min(1., max(0., (t-start)/(end-start)))
    return u*u*u*(10+u*(6*u-15))


@lru_cache(60)
def face(size, weight):
    f = ImageFont.truetype("C:/Windows/Fonts/bahnschrift.ttf", size)
    f.set_variation_by_axes([weight, 100])
    return f


def label(draw, s, x, y, size, weight=600, track=0, opacity=1., color=INK):
    if opacity <= 0:
        return
    f = face(size, weight)
    widths = [f.getlength(ch) for ch in s]
    x -= .5*(sum(widths) + track*(len(widths)-1))
    for ch, width in zip(s, widths):
        draw.text((round(x), round(y)), ch, font=f, anchor="lm", fill=mix(BG, color, opacity))
        x += width+track


def logo(im, x, y, radius, turn, light):
    # Three nested, extruded equilateral glass shells with perspective projection.
    r = round(radius*1.6)+4
    box = (round(x)-r, round(y)-r, round(x)+r, round(y)+r)
    layer = im.crop(box).resize((r*4,r*4))
    draw = ImageDraw.Draw(layer)
    def project(angle, k, z):
        X, Y = k*cos(angle), k*sin(angle)
        Z = z*cos(turn)-X*sin(turn)
        X = X*cos(turn)+z*sin(turn)
        tilt = .24*sin(turn)
        Y, Z = Y*cos(tilt)-Z*sin(tilt), Z*cos(tilt)+Y*sin(tilt)
        scale = radius*2/(1-Z/5)
        return (round(2*r+X*scale),round(2*r+Y*scale+.19*radius)), Z
    faces = []
    for j in range(3):
        angle = -pi/2 + j*(2*pi/3)
        def ring(z):
            return [project(a,k,z) for a,k in [(angle,1),(angle+2*pi/3,1),
                                                  (angle+2*pi/3,.55),(angle,.55)]]
        a,b = ring(.18),ring(-.18)
        for k, side in enumerate([a,b,[a[0],a[1],b[1],b[0]],[a[2],a[3],b[3],b[2]]]):
            tone = [.95,.59,.22][j] if k<2 else [.25,.85,.39][j]
            faces.append((sum(v[1] for v in side),[v[0] for v in side],tone,j,k))
    for _, q, tone, j, k in sorted(faces):
        base = mix((25,43,78), (228,242,255), tone)
        edge = mix((76,118,192), INK, tone)
        draw.polygon(q,base)
        for i in range(90):
            u=i/90
            shine=.48*exp(-((u-light+j*.24)/.16)**2)
            col=mix(mix(base,edge,u*.68),INK,shine)
            draw.polygon([mix(q[0],q[1],u),mix(q[0],q[1],u+1/90),
                          mix(q[3],q[2],u+1/90),mix(q[3],q[2],u)],col)
        draw.line(q+[q[0]],edge,2)
    im.paste(layer.resize((2*r,2*r),Image.Resampling.LANCZOS),box[:2])


def opening(im, draw, t):
    # Same position and angular velocity at both ends of the loop.
    u = t if t < 2 else t-SECONDS
    slide = smooth(u,.73,1.52) + 1-smooth(u,-1.23,-.33)
    appear = 1-smooth(slide,.04,.62)
    label(draw,"Prism",1063+425*slide,526,259,650,-12+slide*23,appear)
    label(draw,"0.2",1430+465*slide,455,65,450,0,appear,ICE)
    logo(im,575+385*slide,533,141+155*slide,
         .15+.15*sin(2*pi*u/SECONDS)+pi*slide*(1 if u>=0 else -1),.7+u*1.6)


def dimensions(draw,t):
    punch = smooth(t,2.25,2.83)
    zoom = smooth(t,3.32,3.92)
    enter = smooth(t,1.28,1.8)
    width = 956 + 478*punch + 1650*zoom
    h = width*9/16
    x,y = round((W-width)/2),round((H-h)/2)
    draw.rectangle((x,y,W-x,H-y),outline=mix(BG, (54,64,80),enter),width=2)
    length = round((50+90*(1-enter))*(1+zoom))
    for a,b in [(1,1),(-1,1),(1,-1),(-1,-1)]:
        X,Y=(x if a==1 else W-x),(y if b==1 else H-y)
        draw.line([(X+length*a,Y),(X,Y),(X,Y+length*b)],ICE,6)
    for i, (start,end) in enumerate(zip("1920 × 1080","2880 × 1620")):
        m = smooth(t,2.22+i*.021,2.62+i*.021)
        size = round(127+62*punch)
        x=960+(i-5)*(72+34*punch)
        color=ICE if i==5 else INK
        op = enter*(1-smooth(t,3.36,3.72))
        for c,v in [(start,m),(end,m-1)]:
            label(draw,c,x,535-v*size*1.28,size,550,0,op*(1-abs(v)),color)


def blade(draw,t,start,duration):
    # A narrow glint traverses the frame on the same angle as the prism.
    u=(t-start)/duration
    if not 0<u<1:
        return
    x=round(-970+3650*u)
    for width,col in [(590,(24,37,62)),(465,ICE),(215,INK),(195,BG)]:
        draw.polygon([(x-width+660,0),(x+660,0),(x,H),(x-width,H)],col)


def frame(t):
    im=Image.new("RGB",(W,H),BG)
    draw=ImageDraw.Draw(im)
    if t<1.38 or t>=5.74:
        opening(im,draw,t)
    elif t<3.82:
        dimensions(draw,t)
    else:
        intro=smooth(t,3.76,4.35)
        out=smooth(t,5.21,5.86)
        v=intro*(1-out)
        label(draw,"FSR 4.1",960-210*(1-intro)+180*out,477,250,650,-10+25*(1-v),v)
        label(draw,"EXPÉRIMENTAL",960,672+62*(1-v),43,450,10+12*(1-v),v,ICE)
    for start in [1.19,3.63,5.55]:
        blade(draw,t,start,.4)
    return im


def score():
    # Short synthesized chimes, soft low hits and band-limited air. No samples.
    hz=48000
    t=np.arange(hz*SECONDS)/hz
    sound=np.zeros((len(t),2))
    rng=np.random.default_rng(42)
    for i,(beat,note) in enumerate([(0.03,440),(1.42,660),(2.43,880),(2.60,1100),
                                    (3.85,554.365),(5.78,329.628),(6.35,440)]):
        u=np.maximum(t-beat,0)
        env=(1-np.exp(-u*230))*np.exp(-u*6)
        ping=env*(np.sin(2*pi*note*u)+.18*np.sin(2*pi*note*2.01*u))
        low=np.sin(2*pi*(63*u+3*(1-np.exp(-u*43))))*np.exp(-u*13)
        for channel in range(2):
            sound[:,channel]+=.17*ping*(1-.18*((i+channel)%2))+.24*low
    for beat in [1.37,2.48,3.81,5.73]:
        air=np.convolve(rng.normal(size=len(t)),np.hanning(24)/12,mode="same")
        for channel in range(2):
            sound[:,channel]+=.19*air*np.exp(-((t-beat+.03-channel*.06)/.092)**2)
    sound*=np.clip((SECONDS-t)*5,0,1)[:,None]
    with wave.open(str(TEMP/"audio.wav"),"wb") as file:
        file.setparams((2,2,hz,0,"NONE","not compressed"))
        file.writeframes((sound*32767).astype("<i2").tobytes())


def render():
    TEMP.mkdir(parents=True,exist_ok=True)
    OUT.mkdir(exist_ok=True)
    if "--preview" in sys.argv:
        sheet=Image.new("RGB",(1440,1080))
        for i,t in enumerate([0,.98,1.39,1.9,2.5,2.95,3.8,4.6,5.55,5.86,6.32,6.95]):
            sheet.paste(frame(t).resize((480,270)),(480*(i%3),270*(i//3)))
        sheet.save(TEMP/"preview.png")
        return
    score()
    cmd=[FF,"-loglevel","error","-y","-f","rawvideo","-pix_fmt","rgb24","-s","1920x1080",
         "-r",str(FPS),"-i","-","-i",str(TEMP/"audio.wav"),"-c:a","aac","-b:a","160k",
         "-c:v","libx264","-threads","2","-preset","veryfast","-crf","16","-pix_fmt","yuv420p",
         "-movflags","+faststart",str(OUT/"prism.mp4")]
    with subprocess.Popen(cmd,stdin=subprocess.PIPE) as proc:
        for i in range(FPS*SECONDS):
            im=frame(i/FPS)
            if i==0:
                im.save(OUT/"cover.png")
            proc.stdin.write(im.tobytes())
        proc.stdin.close()
        if proc.wait():
            raise RuntimeError("video encode failed")
    subprocess.run([FF,"-loglevel","error","-y","-threads","2","-i",str(OUT/"prism.mp4"),
        "-filter_complex_threads","2","-filter_complex",
        "fps=20,scale=800:450:flags=lanczos,split[a][b];[a]palettegen=max_colors=112[p];[b][p]paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle",
        "-loop","0",str(OUT/"prism.gif")],check=True)


if __name__=="__main__":
    render()
