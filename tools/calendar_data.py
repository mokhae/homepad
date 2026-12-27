import holidays, json, datetime as dt, sys
from korean_lunar_calendar import KoreanLunarCalendar as K
A,B=2025,2035
def fix(n):
    n=n.replace('대체 휴일','대체공휴일').replace('신정연휴','신정')
    for s in ('설날','추석'):
        n=n.replace(s+' 전날',s+' 연휴').replace(s+' 다음날',s+' 연휴')
    return n
h={}
for y in range(A,B+1):
    for d,n in holidays.KR(years=y,language='ko').items():
        h[d.isoformat()]=[fix(x) for x in n.split('; ')]
l=[];d=dt.date(A-1,11,20);prev=None;c=K()
while d<=dt.date(B+1,1,31):
    c.setSolarDate(d.year,d.month,d.day)
    k=(c.lunarYear,c.lunarMonth,c.isIntercalation)
    if k!=prev:
        s=d-dt.timedelta(days=c.lunarDay-1)
        l.append([s.isoformat(),c.lunarMonth,1 if c.isIntercalation else 0]);prev=k
    d+=dt.timedelta(1)
f=open(sys.argv[1],'w')
f.write('{\n"holidays": {\n'+',\n'.join('  %s: %s'%(json.dumps(k),json.dumps(v,ensure_ascii=False)) for k,v in sorted(h.items()))+'\n},\n"lunar": [\n'+',\n'.join('  '+json.dumps(x) for x in l)+'\n]\n}\n')
