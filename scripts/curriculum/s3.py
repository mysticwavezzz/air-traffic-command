from a import *
from s1 import T,NOTE
module("dep-basics","s3","Departure control: the first two minutes",14,3,"dep-climb rad-separation","radar-identification vectoring vzdc-rdu-departure radar-separation","Identify a departure, climb it and put it on its way.",[
 S("This is Raleigh departure. We do departures alone first. Most of this is waiting for the right moment and then saying one sentence.",A("open_panel",panel="scope"),A("highlight_element",element="scope",label="Raleigh departure")),
 S("A crew calls: Raleigh departure, Delta four twenty six, one thousand five hundred, climbing six thousand. You look for it near the end of the runway, compare the altitude, and say radar contact.",A("show_reference_card",rule="radar-identification"),ask="s3-contact"),
 S("Now climb it, if nothing is above. Jets go to twelve thousand here. Do not leave it at six thousand because you forgot; the crew was told to expect more.",A("show_reference_card",rule="vzdc-rdu-departure"),ask="s3-climb"),
 S("Turn it on course when it is high enough. A jet is not turned below three thousand feet, for the noise and for the tower's traffic.",A("show_reference_card",rule="vectoring"),ask="s3-turn"),
 S("What do you keep? Three miles, or a thousand feet. Two departures one behind the other on the same track lose or gain distance with speed. Look at the speeds.",A("show_reference_card",rule="radar-separation"),ask="s3-sep"),
 S("Here is a real one. I climb it, step by step.",walk="show climb"),
 S("And I send it on its way.",walk="show direct"),
 S("The next one is yours.",walk="try climb"),
],"KRDU","OXFRD5 HOOKZ5",quiz="s3-contact s3-climb s3-turn s3-sep",demo="dep-demo",exercise="dep-ex",limits=NOTE+" The route after the departure is the simulation's own; the sectors around Raleigh are worked by the computer.")
module("dep-handoffs","s3","Handing off to the center",10,3,"coord-phone dep-climb","handoff handoff-first comm-transfer vzdc-rdu-departure","Get every departure to the next sector in time.",[
 S("Before an aircraft leaves your air, the next controller has to have accepted it. You flash it, they take it, then you change its frequency. In this order.",A("show_reference_card",rule="handoff"),A("highlight_element",element="scope",label="Offer it from its data block"),ask="s3-order"),
 S("North and northeast departures go to Washington sector twenty. Those over HOOKZ, HURIC and ROZBO go to sector nine.",A("show_reference_card",rule="vzdc-rdu-departure"),ask="s3-who"),
 S("Send it only when there is nothing left between it and anybody of yours. The next controller must not have to solve your problem in the first minute.",A("show_reference_card",rule="comm-transfer")),
 S("I do one, from the offer to the last call.",walk="show handoff"),
 S("It was taken. Only now does the crew change.",walk="show contact"),
 S("The next one is yours.",walk="try handoff"),
],"KRDU",quiz="s3-order s3-who",demo="dep-demo",exercise="dep-hand-ex",limits=NOTE)
module("app-sequence","s3","Approach control: making a line",16,4,"app-sequence rad-separation","vzdc-rdu-approach speed-control vectoring radar-separation","Take arrivals from several directions and decide who is first.",[
 S("Now arrivals, without departures. They come from the corners: ALDAN in the north, BLOGS, DMSTR and BUZZY in the south, and so on. Each has a published way in.",A("open_chart",chart="ALDAN"),A("annotate_chart",chart="ALDAN",word="ALDAN",nth="2",label="From the north",shape="circle")),
 S("The first sentence to an arrival tells it what to expect: the approach and the runway. Then the crew can set up.",A("show_reference_card",rule="vzdc-rdu-approach"),ask="s3-expect"),
 S("Decide the order early. Who is nearest, who is fastest? Number one keeps its speed. Number two slows down first, before you turn it. Speed is cheaper than vectors.",A("show_reference_card",rule="speed-control"),ask="s3-speed"),
 S("If speed is not enough, turn one away from the line and back. A turn of twenty degrees for a minute costs about a mile."),
 S("There are always two or three ways to do it. First come, first served is one. Putting the fast one first is another. What counts is that the space is there at the end.",ask="s3-two"),
 S("Here comes one. The center offers it.",walk="show accept"),
 S("The first thing that we say to it.",walk="show expect"),
 S("Now one that needs a turn.",walk="show turn"),
 S("The next arrival is yours.",walk="try expect"),
],"KRDU","ALDAN BLOGS",quiz="s3-expect s3-speed s3-two",demo="app-demo",exercise="app-ex",limits=NOTE)
module("app-final","s3","Turning onto the final",14,4,"app-final app-sequence","final-vectors approach-clearance vzdc-rdu-approach","Bring an aircraft onto the localizer at the right place, angle and height, and clear it.",[
 S("This is the approach for runway five left. The final approach course is zero five four, and the localizer frequency 109.1.",A("open_chart",chart="ILS5L"),A("highlight_chart_region",chart="ILS5L",word="054°",label="Final approach course"),A("highlight_chart_region",chart="ILS5L",word="109.1",label="Localizer")),
 S("Bring the aircraft in at thirty degrees or less, so that it can turn onto the line without going through it. It joins at least two miles outside the approach gate, or farther if the weather is low.",A("open_chart",chart="ILS5L"),A("annotate_chart",chart="ILS5L",word="WEPAS",label="Final approach fix",shape="circle"),A("show_reference_card",rule="final-vectors"),ask="s3-intercept"),
 S("It has to be below the glide path when it joins. For five left: two thousand two hundred inside ten miles, three thousand, or four thousand farther out.",A("open_chart",chart="ILS5L"),A("highlight_chart_region",chart="ILS5L",word="2200",nth="4",label="Glide slope intercept"),ask="s3-below"),
 S("The clearance has four parts: where it is, the heading, the altitude until it is on the line, and the clearance. Four miles from WEPAS, turn right heading zero three zero, maintain two thousand two hundred until established on the localizer, cleared I L S runway five left approach.",A("show_reference_card",rule="approach-clearance"),ask="s3-ptac"),
 S("Then to the tower, not later than five miles out."),
 S("Now a real one, step by step.",walk="show approach"),
 S("And on to the tower.",walk="show contact"),
],"KRDU","ILS5L ILS5R",quiz="s3-intercept s3-below s3-ptac s3-tower",demo="app-demo",exercise="app-final-ex",limits=NOTE)
module("s3-combined","s3","Departures and arrivals together",10,5,"app-sequence dep-climb rad-separation","duty-priority radar-separation vzdc-rdu-approach vzdc-rdu-departure","Work both without losing either.",[
 S("Now both. The danger is that you look at one and forget the other. Go around the scope in the same order: final, downwind, arrivals, departures, handoffs. Then again."),
 S("Keep arrivals and departures apart by altitude by plan: arrivals come in at six thousand and above, departures stay below until they are clear. Then you climb them.",A("show_reference_card",rule="vzdc-rdu-approach"),ask="s3-cross"),
 S("If everything happens at once: separation first, then the final, then the rest. A departure can level off for a minute. A final cannot wait.",A("show_reference_card",rule="duty-priority"),ask="s3-first"),
],"KRDU",quiz="s3-cross s3-first",exercise="s3-both-ex",limits=NOTE)
def E(id,title,brief,minutes,rate,shows,**k): ex(id,title,"approach",brief,k.pop("start",T),minutes,rate,shows,flow="northeast",**k)
HO=("coord-phone","departure offered to the next sector","handoff.offered",{},3)
CL=("app-final","approach clearance","clearance.issued",{"text":"approach"},3)
TW=("coord-phone","arrival sent to the tower","clearance.issued",{"text":"tower"},3)
E("dep-demo","Departure control, shown","The instructor works departures.",15,24,[HO[:4]+(1,)],only="departures",score=0,aircraft=1,errors=0.5,calm=True)
E("app-demo","Approach control, shown","The instructor builds a line of arrivals.",20,18,[CL[:4]+(1,)],only="arrivals",score=0,aircraft=1,errors=0.5,calm=True)
E("dep-ex","Departures only","Climb them and put them on their way.",30,18,[HO],only="departures",allow=2,calm=True)
E("dep-hand-ex","Departures and the center","A little busier. Every one is handed off in time.",35,24,[HO[:4]+(5,)],only="departures",allow=1,calm=True)
E("app-ex","Two streams, one runway","Arrivals from more than one side.",35,14,[CL],only="arrivals",allow=2,calm=True,solutions="First come, first served, or the faster one first; by speed or by vectors. Any order counts that keeps the space.")
E("app-final-ex","Onto the final","Turn them on and clear them.",35,18,[CL[:4]+(4,),TW],only="arrivals",allow=1,calm=True)
E("s3-both-ex","Departures and arrivals","Both together.",40,24,[CL,HO],allow=1,calm=True)
E("s3-dep-check","S3 check: departure control","Departures only, and nobody helps you.",35,24,[HO[:4]+(6,)],only="departures",score=78,aircraft=7,allow=1)
E("s3-app-check","S3 check: approach control","Arrivals only, and nobody helps you.",40,18,[CL[:4]+(5,),TW[:4]+(4,)],only="arrivals",score=78,aircraft=6,allow=1)
E("s3-check","S3 check: all of it","Departures and arrivals together. The last part of the check.",45,26,[CL[:4]+(3,),HO[:4]+(4,)],score=78,aircraft=9,allow=1)
s="s3"
q("s3-contact",s,"dep-climb","radar-identification","When may you say radar contact to a departure?",["When it calls","When you have identified it on the display","After 10 miles","When the tower says so"],1,"You have to know which target it is.")
q("s3-climb",s,"dep-climb","vzdc-rdu-departure","To what altitude does Raleigh departure climb a jet?",["6,000","10,000","12,000","17,000"],2,"Twelve thousand, and the center goes on from there.")
q("s3-turn",s,"dep-climb","vzdc-rdu-departure","How low may you turn a jet departure at Raleigh?",["500 feet","Not below 3,000 feet or a few miles out","At once","10,000 feet"],1,"It stays on the tower's heading until then.")
q("s3-sep",s,"rad-separation","radar-separation","What is the usual radar separation for approach control?",["5 miles or 2,000 feet","3 miles or 1,000 feet","1 mile","10 miles"],1,"Three miles or a thousand feet, and more behind heavy aircraft.")
q("s3-order",s,"coord-phone","handoff","What is the right order?",["Frequency change, offer, accepted","Offer, accepted, frequency change","Accepted, offer, frequency change","It does not matter"],1,"No aircraft goes to a controller who has not taken it.")
q("s3-who",s,"coord-phone","vzdc-rdu-departure","A departure over HOOKZ goes to which sector of the center?",["Sector 20","Sector 9","Sector 32","The tower"],1,"HOOKZ, HURIC and ROZBO go to sector 9.")
q("s3-expect",s,"app-sequence","vzdc-rdu-approach","What does an arrival hear from the first radar controller?",["Its gate","Which approach and runway to expect","The score","Nothing special"],1,"So that the crew can prepare.")
q("s3-speed",s,"app-sequence","speed-control","Two arrivals are too close, one behind the other. What do you try first?",["Slow the second one","Turn both","Speed up the second one","Send the first away"],0,"Speed early is less work than vectors late.")
q("s3-two",s,"app-sequence","first-served","Which order is right for two arrivals that are equally far?",["Always the bigger one first","Any that keeps the space and has a reason","Alphabetical","Always the one from the north"],1,"Several solutions are right.")
q("s3-intercept",s,"app-final","final-vectors","What is a good angle to join the final?",["90 degrees","30 degrees or less","60 degrees","It does not matter"],1,"With more it flies through the course.")
q("s3-below",s,"app-final","final-vectors","How should the aircraft be to the glide path when it joins?",["Above it","At or below it","Exactly 1,000 feet above","It does not matter"],1,"It takes the glide path from below.")
q("s3-ptac",s,"app-final","approach-clearance","What must an aircraft on a vector be told with its approach clearance?",["An altitude to keep until it is established","The gate","The wind in the tower","Its place in the airline"],0,"Until it is on a published part it has only the altitude that you give.")
q("s3-tower",s,"app-final","vzdc-rdu-approach","How far out does an arrival go to Raleigh tower at the latest?",["1 mile","5 miles","15 miles","On the runway"],1,"Not later than five miles.")
q("s3-cross",s,"rad-separation","vzdc-rdu-approach","How are arrivals and departures kept apart where they cross?",["By luck","By altitude: one stays below until it is past","By asking crews","By colour"],1,"A plan by altitude works even when you look elsewhere.")
q("s3-first",s,"gen-airspace","duty-priority","The final needs a turn now, a departure calls, and a handoff flashes. What first?",["The handoff","The turn onto the final","The departure","The phone"],1,"It cannot wait, and the others can for some seconds.")
q("s3-alert",s,"rad-separation","safety-alert","Two aircraft will come too close. What do you say first?",["Good day","Traffic alert, and what to do now","Say again","Stand by"],1,"A safety alert comes before everything.")
oral("s3-o-seq",s,"app-sequence","vzdc-rdu-approach","Two arrivals from opposite sides reach the base turn at the same time. What do you do?",["altitude|1000|1 000|thousand|vertical|above|below","speed|slow|vector|turn|extend|first|second"],"A thousand feet between them until one is on the final, and one of them is slowed or extended to be second.")
oral("s3-o-ptac",s,"app-final","approach-clearance","Give me an approach clearance for the I L S runway five left, on a vector.",["mile|from","heading","maintain|altitude|until established","cleared"],"Position, heading, altitude until established, and the clearance.")
oral("s3-o-hand",s,"coord-phone","handoff","Tell me how a departure gets from you to the center.",["offer|flash|handoff|hand off|initiate","accept|take","frequency|contact"],"Offer it, wait until it is accepted, then change the frequency, before the boundary.")
oral("s3-o-dep",s,"dep-climb","radar-identification","A departure calls you for the first time. What do you check, and what do you say?",["identif|radar contact|see|target","altitude","climb|heading|direct"],"Identify it, check its altitude, radar contact, and climb it.")
