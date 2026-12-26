from a import *
CN="The sectors are the simulation's own data and not checked against the FAA's current ones; their altitude limits are practice values."
T="2026-12-22T15:00:00Z"
module("ctr-sector","c1","The sector and how to look at it",14,3,"ctr-sector rad-separation","vzdc-zdc-split radar-separation","Know the outline of Gordonsville and scan it.",[
 S("This is Washington Center, sector 32, Gordonsville, on 133.725. A line on the display goes around what is yours. Everything outside it is somebody else's, with a number.",A("open_panel",panel="scope"),A("highlight_element",element="scope",label="Your sector is outlined")),
 S("When few people are on, one controller works all of the center as this sector. As traffic grows it is split: first the south and east go to Brooke, sector 12.",A("show_reference_card",rule="vzdc-zdc-split"),ask="c1-split"),
 S("The distance is five miles here, not three, because the picture comes from radars far away. Or a thousand feet.",A("show_reference_card",rule="radar-separation"),ask="c1-sep"),
 S("Scan by looking for pairs. For each aircraft ask: who else is at its altitude, or goes through it, in the next ten minutes? Aircraft go eight miles in a minute, so problems are far away when you first see them.",ask="c1-scan"),
 S("Now one real instruction, step by step.",walk="show descend"),
 S("The next one is yours.",walk="try descend"),
],"ZDC32",quiz="c1-split c1-sep c1-scan",demo="ctr-demo",exercise="ctr-first",limits=CN)
module("ctr-boundary","c1","Boundaries, handoffs and point outs",12,4,"ctr-boundary coord-phone","sector-boundary handoff vzdc-zdc-turns","Never let an aircraft into a sector that has not taken it.",[
 S("The line is a wall until the other side opens the door. You offer the aircraft early, two or three minutes before the line, and look whether it was taken.",A("open_panel",panel="scope"),A("highlight_element",element="scope",label="Neighbors have numbers"),A("show_reference_card",rule="sector-boundary"),ask="c1-wall"),
 S("If it was not taken, you call. If that fails, you turn the aircraft before the line. It is embarrassing and it is right.",ask="c1-nottaken"),
 S("If it only cuts through a corner for a minute, you make a point out instead: you tell the other controller, they approve, and you keep it on your frequency."),
 S("The one who receives it may turn it a little at once, twenty degrees either way. Its altitude waits until the line.",A("show_reference_card",rule="vzdc-zdc-turns"),ask="c1-turns"),
 S("I hand one off, from the offer to the last call.",walk="show handoff"),
 S("It was taken. Now the crew changes the frequency.",walk="show contact"),
 S("The next one is yours.",walk="try handoff"),
],"ZDC32",quiz="c1-wall c1-nottaken c1-turns",demo="ctr-demo",exercise="ctr-hand-ex",limits=CN)
module("ctr-arrivals","c1","Bringing arrivals down",14,4,"ctr-sector app-sequence","vzdc-zdc-ric vzdc-pct-ric speed-control","Meet the restrictions before the boundary, with space between them.",[
 S("Approach controls want their arrivals in a certain way: at an altitude, at a place, with miles between them. It is written in agreements. For Richmond from the west: flight level two seven zero, then two one zero.",A("show_reference_card",rule="vzdc-zdc-ric"),ask="c1-restrict"),
 S("Count back. A jet comes down about three hundred feet in a mile. From flight level three five zero to two one zero is fourteen thousand feet: about forty five miles before the place.",ask="c1-down"),
 S("For miles in trail, speed again. Find the slowest one and fit the others to it. Say it early: ten knots for ten minutes is more than a mile and a half.",A("show_reference_card",rule="speed-control"),ask="c1-trail"),
],"ZDC32",quiz="c1-restrict c1-down c1-trail",exercise="ctr-arr-ex",limits=CN)
def E(id,title,brief,minutes,rate,shows,**k): ex(id,title,"center",brief,T,minutes,rate,shows,facility="ZDC32",**k)
HO=("coord-phone","aircraft offered to the next sector","handoff.offered",{},3)
AC=("ctr-boundary","aircraft taken from another sector","handoff.accepted",{},3)
E("ctr-demo","The center, shown","The instructor works the sector.",15,24,[HO[:4]+(1,)],score=0,aircraft=1,errors=0.5,calm=True)
E("ctr-first","Your first sector","A few aircraft at a time.",30,18,[AC],allow=2,calm=True)
E("ctr-hand-ex","In and out","Every one is taken and passed on in time.",40,24,[AC[:4]+(4,),HO],allow=1,calm=True)
E("ctr-arr-ex","Arrivals","Bring them down before the boundary.",40,26,[AC[:4]+(4,),HO],allow=1,calm=True,solutions="By speed, by altitude or by vectors.")
E("c1-check","C1 check: Gordonsville","An hour in the sector, and nobody helps you.",50,28,[AC[:4]+(7,),HO[:4]+(5,)],score=80,aircraft=9,allow=1)
s="c1"
q("c1-split",s,"ctr-sector","vzdc-zdc-split","One controller works the whole center. As which sector?",["12, Brooke","32, Gordonsville","19","52"],1,"Gordonsville, on 133.725; Brooke is the first to be split off.")
q("c1-sep",s,"rad-separation","radar-separation","What is the distance between aircraft at the same altitude in the center?",["3 miles","5 miles","10 miles","1 mile"],1,"Five miles.")
q("c1-scan",s,"ctr-sector","radar-separation","Two jets fly toward each other, 60 miles apart. How long until they meet?",["About 4 minutes","About 10 minutes","About 1 minute","20 minutes"],0,"Together they close about sixteen miles in a minute.")
q("c1-wall",s,"ctr-boundary","sector-boundary","The next sector has not taken your handoff, and the line is three miles away. What do you do?",["Send it over anyway","Turn it, and call","Change its code","Nothing"],1,"It does not go in without agreement.")
q("c1-nottaken",s,"ctr-boundary","sector-boundary","What is the first thing when a handoff is not taken?",["Call the other controller","Descend the aircraft","Tell the supervisor","Hold all traffic"],0,"Call, and be ready to turn it.")
q("c1-turns",s,"ctr-boundary","vzdc-zdc-turns","You have just received an aircraft that is still in the other sector. What may you do?",["Anything","Turn it up to 20 degrees","Descend it","Nothing"],1,"A small turn; altitude waits for the line.")
q("c1-restrict",s,"ctr-sector","vzdc-zdc-ric","Why does an arrival have to be at an altitude before the boundary?",["It saves fuel","The next controller plans with it, and it is agreed","The crew likes it","For the weather"],1,"The agreement keeps it away from their other traffic.")
q("c1-down",s,"ctr-sector","vzdc-zdc-ric","A jet has to lose 12,000 feet. About how many miles does it need?",["10","20","40","100"],2,"About three hundred feet in a mile.")
q("c1-trail",s,"app-sequence","speed-control","You need 10 miles between arrivals and have 7. What do you do first?",["Slow the ones behind, early","Descend the first","Turn all of them","Speed up the last"],0,"Speed, early.")
q("c1-relief",s,"coord-phone","relief","You take over the sector. What do you want to hear?",["Traffic, weather, restrictions and what is not done yet","The score","The names of the crews","Nothing"],0,"The briefing has all of it.")
q("c1-lost",s,"gen-unusual","lost-comm","An aircraft does not answer any more. What does it do?",["Lands at once","Flies the route and altitudes the rules for lost communication give","Turns back","Circles"],1,"You know what it will do, and keep others away.")
q("c1-emer",s,"gen-unusual","emergency","A crew declares an emergency. What do you need first?",["Its nature and what the crew wants","The airline's address","A new code for everybody","A report"],0,"Then fuel and people on board, when there is time.")
oral("c1-o-hand",s,"ctr-boundary","sector-boundary","An aircraft is near the line and nobody has taken it. What do you do?",["call|coordinate|phone|line","turn|hold|vector|not enter|keep"],"Call the sector, and turn the aircraft before the line if it is not taken.")
oral("c1-o-scan",s,"ctr-sector","radar-separation","How do you scan your sector?",["pair|altitude|conflict|crossing|same","again|order|boundary|minutes|ahead|regular"],"In a fixed order, for pairs at the same altitude or crossing it, minutes ahead.")
oral("c1-o-trail",s,"app-sequence","speed-control","You need ten miles in trail. How do you get it?",["speed|slow","early|vector|turn"],"With speed, early, and with vectors if that is not enough.")
