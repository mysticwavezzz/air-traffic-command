import json
C=dict(version="2026-12-26.1", notice="A simulation for learning. It is not connected with the FAA, VATSIM, VATUSA or the virtual Washington center, awards none of their ratings, and is not for real air traffic control.")
def comp(id,title,area,rules,remedy): return dict(id=id,title=title,area=area,rules=rules.split(),remedy=remedy)
C["competencies"]=[
 comp("gen-network","How the network and its training work","general","gcap-ratings gcap-topdown vzdc-endorsements vzdc-training-path vzdc-written vzdc-solo vzdc-consolidation","obs-welcome"),
 comp("gen-airspace","Who controls what","general","duty-priority first-served","obs-airspace"),
 comp("radio-phrase","Clear transmissions","general","message-format numbers takeoff-phrase no-conditional","obs-radio"),
 comp("radio-readback","Hearing what is read back","general","readback readback-hold-short","del-voice"),
 comp("coord-phone","Coordination by telephone and handoff","general","handoff comm-transfer relief handoff-first vzdc-zdc-turns","gnd-runways"),
 comp("del-plan","Reviewing and correcting a flight plan","delivery","vzdc-rdu-clearance amend-clearance","del-plan"),
 comp("del-chart","Choosing a departure procedure from the charts","delivery","vzdc-ric-clearance","del-chart"),
 comp("del-altitude","Altitudes by direction, type and equipment","delivery","flight-direction rvsm","del-aircraft"),
 comp("del-clearance","Complete clearances","delivery","ifr-clearance vzdc-rdu-frequency","del-voice"),
 comp("del-pdc","Digital clearances","delivery","vzdc-rdu-pdc","del-pdc"),
 comp("del-vfr","VFR departures","delivery","vzdc-rdu-vfr vfr-altitude","del-vfr"),
 comp("gnd-push","Pushbacks and the ramps","ground","","gnd-push"),
 comp("gnd-route","Taxi routes","ground","taxi-route vzdc-rdu-ground vzdc-ric-ground","gnd-taxi"),
 comp("gnd-runway","Keeping traffic off runways","ground","cross-explicit cross-traffic vehicle-runway","gnd-runways"),
 comp("gnd-atis","Current information","ground","atis weather-duty","gnd-taxi"),
 comp("twr-runway","Runway separation","tower","same-runway-dep same-runway-arr landing-clearance cancel-takeoff","twr-arrivals"),
 comp("twr-luaw","Line up and wait","tower","luaw luaw-combined","twr-departures"),
 comp("twr-wake","Wake turbulence","tower","wake-dep","twr-departures"),
 comp("twr-heading","Departure headings and releases","tower","vzdc-rdu-tower vzdc-rdu-release vzdc-ric-release vzdc-ric-tower flow-time","twr-departures"),
 comp("dep-climb","Departure control","departure","radar-identification vectoring vzdc-rdu-departure","dep-basics"),
 comp("rad-separation","Radar separation","approach","radar-separation safety-alert visual-separation","app-sequence"),
 comp("app-sequence","Building a sequence","approach","speed-control vzdc-rdu-approach vzdc-pct-ric","app-sequence"),
 comp("app-final","Turning onto the final and clearing the approach","approach","final-vectors approach-clearance","app-final"),
 comp("ctr-sector","Working a sector","center","vzdc-zdc-split vzdc-zdc-ric","ctr-sector"),
 comp("ctr-boundary","Boundaries and handoffs","center","sector-boundary vzdc-pct-points","ctr-boundary"),
 comp("sup-shift","Running a shift","general","in-charge combining active-runway rest pilot-deviation","cic-shift"),
 comp("gen-unusual","Things that go wrong","general","emergency lost-comm","sup-unusual"),
]
def aw(id,title,like,order,career="",kind="rating"):
    d=dict(id=id,title=title,like=like,kind=kind,order=order)
    if career: d["career"]=career
    return d
C["awards"]=[
 aw("sim-obs","Simulated Observer, basic examination passed","OBS. The examination opens training; it is not a rating",0),
 aw("sim-s1","Simulated S1, clearance delivery and ground","Developing Controller (S1)",1,"v-ground"),
 aw("sim-s2","Simulated S2, tower","Aerodrome Controller (S2)",2,"v-tower"),
 aw("sim-s3","Simulated S3, terminal radar","Terminal Controller (S3)",3,"v-approach"),
 aw("sim-c1","Simulated C1, Washington Center","Enroute Controller (C1), with the endorsement for Washington Center",4,"v-center"),
]
def course(id,title,about,requires=(),rating="",written="",oral="",skills=(),facility="",optional=False,unavailable=""):
    d=dict(id=id,title=title,about=about)
    for k,v in dict(requires=list(requires),rating=rating,written=written,oral=oral,skills=list(skills),facility=facility,optional=optional,unavailable=unavailable).items():
        if v: d[k]=v
    return d
C["courses"]=[
 course("obs","Observer: before you control","What the network is, how the radio works, who controls what, and the local rules. It ends with a basic examination, which lets you train and is not a rating.",rating="sim-obs",written="obs-written"),
 course("s1","S1: Clearance delivery and ground","Raleigh-Durham. Flight plans, charts, clearances by voice and by data link, VFR departures, then the ramps, taxi routes and runway crossings.",["obs"],"sim-s1","s1-written","s1-oral",["s1-del-check","s1-gnd-check"],"KRDU"),
 course("s2","S2: Tower","Raleigh-Durham. Departures on their headings, arrivals, wake turbulence, releases, go-arounds and the traffic pattern.",["s1"],"sim-s2","s2-written","s2-oral",["s2-check"],"KRDU"),
 course("s3","S3: Terminal radar","Raleigh-Durham. Departure control and approach control are taught one at a time, and then together.",["s2"],"sim-s3","s3-written","s3-oral",["s3-dep-check","s3-app-check","s3-check"],"KRDU"),
 course("c1","C1: Washington Center","Sector 32, Gordonsville, and its neighbors: scanning, handoffs, crossing restrictions and arrivals in trail.",["s3"],"sim-c1","c1-written","c1-oral",["c1-check"],"ZDC32"),
 course("cic","Controller-in-charge and supervisor","Runways, staffing, combining positions and what to do when something goes wrong.",["s2"],optional=True),
 course("mentor","Mentor and instructor","How to teach a session: brief, watch, say little, debrief. You practise it by reviewing sessions.",["s2"],optional=True),
 course("tmu","Traffic management and data-side","Departure times, spacing and planning ahead.",["s3"],optional=True),
 course("tier1","Tier 1 endorsements: Baltimore, Dulles and National","Tower, ground and delivery at the larger airports.",["s1"],optional=True,unavailable="There is no surface map or procedure data for these airports in this version, so there is nothing to practise on."),
 course("pct","Potomac approach endorsements","The approach areas around Baltimore, Dulles and National.",["s3"],optional=True,unavailable="These areas are not simulated in this version. The James River area around Richmond is, in the career."),
]
M=[]; Q=[]; X=[]
def A(tool,**k): return dict(tool=tool,args=k) if k else dict(tool=tool)
def S(say,*do,ask="",walk=""):
    d=dict(say=say)
    if walk: d["walk"]=walk
    if do: d["do"]=list(do)
    if ask: d["ask"]=ask
    return d
def module(id,course,title,minutes,difficulty,comps,rules,goal,steps=(),facility="",charts="",requires="",limits="",demo="",exercise="",quiz="",unavailable=""):
    d=dict(id=id,course=course,title=title,minutes=minutes,difficulty=difficulty,competencies=comps.split(),rules=rules.split(),goal=goal)
    for k,v in dict(facility=facility,charts=charts.split(),requires=requires.split(),limits=limits,unavailable=unavailable,steps=list(steps),demo=demo,exercise=exercise,quiz=quiz.split()).items():
        if v: d[k]=v
    M.append(d)
def q(id,course,comp,rule,text,options,answer,why,accept=None,oral=False):
    d=dict(id=id,course=course,competency=comp,text=text,why=why,rule=rule,answer=answer)
    if options: d["options"]=options
    if accept: d["accept"]=[a.split("|") for a in accept]
    if oral: d["oral"]=True
    Q.append(d)
def oral(id,course,comp,rule,text,accept,why): q(id,course,comp,rule,text,None,0,why,accept,True)
def ex(id,title,kind,brief,start,minutes,rate,shows,facility="KRDU",also="",errors=1.0,score=70,aircraft=4,allow=1,plans="",events=(),**k):
    d=dict(id=id,title=title,facility=facility,kind=kind,brief=brief,start=start,minutes=minutes,rate=rate,errors=errors,score=score,aircraft=aircraft,allow=allow,
      shows=[dict(competency=s[0],what=s[1],event=s[2],least=s[4],**({"data":s[3]} if s[3] else {}),**({"any":True} if len(s)>5 else {})) for s in shows])
    if also: d["also"]=also.split()
    if plans: d["plans"]=plans.split()
    if events: d["events"]=[dict(after_s=a,kind=b,what=c) for a,b,c in events]
    d.update(k); X.append(d)
