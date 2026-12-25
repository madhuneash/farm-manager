"""Writes packaging/licences/THIRD-PARTY-NOTICES.txt: the licences of the libraries inside the Windows and Android apps.
Run from the project folder after changing a library:  python packaging/notices.py
"""
import subprocess,os,json,re
def go(*a,env=None): return subprocess.run(['go',*a],capture_output=True,text=True,env={**os.environ,**(env or {})}).stdout
mods={}
for osn,arch in (('windows','amd64'),('android','arm64')):
    for l in go('list','-deps','-f','{{with .Module}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}','./cmd/farm-manager',env={'GOOS':osn,'GOARCH':arch}).splitlines():
        p,v,d=l.split('|')
        if v: mods[p]=(v,d)
out=['Farm Manager is under the MIT licence (LICENSE). It includes these open-source libraries, under their own licences.','']
miss=[]
def block(t,b): out.extend(['='*78,t,'='*78,b.strip(),''])
g=go('env','GOROOT').strip(); block('Go standard library',open(g+'/LICENSE',encoding='utf-8').read())
for p,(v,d) in sorted(mods.items()):
    fs=[f for f in sorted(os.listdir(d)) if re.match(r'(?i)(licen[cs]e|copying|notice|authors$)',f) and os.path.isfile(d+'/'+f)]
    if not [f for f in fs if not f.upper().startswith('AUTH')]: miss.append(p)
    block(f'{p} {v}','\n\n'.join(open(d+'/'+f,encoding='utf-8',errors='replace').read().strip() for f in fs))
block('Android app: AndroidX, Jetpack Compose, Kotlin, kotlinx, Guava, JSpecify, javax.inject, Firebase and DataTransport',
      'Apache License 2.0, as printed in full above. Copyright The Android Open Source Project, Google LLC, JetBrains s.r.o.\n'
      'and Kotlin contributors, The Guava Authors, The JSpecify Authors, The JSR-330 Expert Group.')
block('Android app: Google Play services code scanner and ML Kit',
      'Provided by Google under the Android Software Development Kit License (https://developer.android.com/studio/terms.html) and\n'
      'the ML Kit terms (https://developers.google.com/ml-kit/terms). They are not open source.')
print(len(mods),'modules, no licence file:',miss)
open('packaging/licences/THIRD-PARTY-NOTICES.txt','w',encoding='utf-8',newline='\n').write('\n'.join(out))
