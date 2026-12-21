from PIL import Image, ImageDraw, ImageFont, ImageFilter
import random, sys
random.seed(1)
def page(path, lines, size=(1500,2000), rot=0):
    im=Image.new('RGB',size,(235,228,210)); d=ImageDraw.Draw(im)
    y=150
    for text, fs, bold in lines:
        f=ImageFont.truetype('/usr/share/fonts/truetype/dejavu/DejaVuSerif%s.ttf'%('-Bold' if bold else ''), fs)
        d.text((120,y), text, font=f, fill=(30,30,40)); y+=int(fs*1.6)
    im=im.filter(ImageFilter.GaussianBlur(1.0)).rotate(rot, expand=False, fillcolor=(235,228,210))
    im.save(path, quality=88)
page('cover.jpg',[('Peter Bruce',70,False),('Żeglowanie',110,True),('w trudnych',110,True),('warunkach',110,True),('Wydanie 6',50,False),('Alma-Press',50,False)])
page('copyright.jpg',[('Tytuł oryginału: Heavy Weather Sailing',34,False),('Copyright © 2022 by Oficyna Wydawnicza Alma-Press',34,False),('Tłumaczenie: Milka Jung, Jacek Kijewski',34,False),('Wydanie szóste, Warszawa 2022',34,False),('ISBN 978-83-7020-848-6',40,False),('Druk i oprawa: Drukarnia Sowa',34,False)], rot=2)
