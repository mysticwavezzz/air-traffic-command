from a import *
from s1 import T,NOTE
module("twr-departures","s2","Departures",16,3,"twr-heading twr-luaw twr-wake twr-runway","vzdc-rdu-tower vzdc-rdu-release wake-dep luaw takeoff-phrase same-runway-dep","Clear departures one after the other, on the right heading and with the right space.",[
 S("You are Raleigh tower, 127.45. The runways are yours. Before every takeoff clearance: look at the runway, look at the final, look at who went last."),
 S("At Raleigh the takeoff clearance has a heading. Look at where the flight is going: north sector or south sector. With runways five, jets for the north get zero three five, and jets for the south fly runway heading.",A("open_panel",panel="map"),A("annotate_map",runway="5L",label="Northeast"),A("show_reference_card",rule="vzdc-rdu-tower"),ask="s2-heading"),
 S("So: American eight nineteen, wind one two zero at four, runway five left, fly runway heading, cleared for takeoff. The words cleared for takeoff come only when it may really go.",A("show_reference_card",rule="takeoff-phrase"),ask="s2-words"),
 S("Then space. Behind a heavy aircraft a smaller one waits, because the air behind it turns. The table is on the card. If you do not remember it, look it up; nobody minds.",A("show_reference_card",rule="wake-dep"),ask="s2-wake"),
 S("Line up and wait puts the next one on the runway while the last one rolls. It is for ninety seconds, not for five minutes, and not with somebody cleared to land on the same runway.",A("show_reference_card",rule="luaw"),ask="s2-luaw"),
 S("You need no call to departure control while everything is standard. After a go-around, or for any other heading, you do.",A("show_reference_card",rule="vzdc-rdu-release"),ask="s2-release"),
 S("Now a real departure, slowly. Watch the three looks that come before the words.",walk="show takeoff"),
 S("The next one is yours.",walk="try takeoff"),
],"KRDU",quiz="s2-heading s2-words s2-wake s2-luaw s2-release",demo="twr-demo",exercise="twr-dep-ex",limits=NOTE)
module("twr-arrivals","s2","Arrivals",12,3,"twr-runway","landing-clearance same-runway-arr vzdc-rdu-tower","Land aircraft and get them off the runway.",[
 S("An arrival calls you on the final, usually six to ten miles out. You tell it the runway and the wind, and if it is not the first, its number.",A("show_reference_card",rule="landing-clearance"),ask="s2-land"),
 S("The one in front has to be off the runway, or far enough down it, before the next one crosses the threshold.",A("show_reference_card",rule="same-runway-arr"),ask="s2-behind"),
 S("If it will not work, send the arrival around, early and without hesitation. Go around, and then a heading and an altitude: four thousand for a jet, two thousand for the others.",A("show_reference_card",rule="vzdc-rdu-release"),ask="s2-goaround"),
 S("When it has turned off, look at where it is. If there is another runway between it and its gate, you take it across before you give it to ground.",A("open_panel",panel="map"),A("show_reference_card",rule="vzdc-rdu-tower")),
 S("Here is an arrival. I clear it, step by step.",walk="show land"),
 S("The next one is yours.",walk="try land"),
],"KRDU","ILS5L ILS5R",quiz="s2-land s2-behind s2-goaround",demo="twr-demo",exercise="twr-arr-ex",limits=NOTE)
module("twr-mixed","s2","Both at once",12,4,"twr-runway twr-wake twr-luaw twr-heading","same-runway-arr same-runway-dep luaw cancel-takeoff","Fit departures between arrivals.",[
 S("Count in time, not in miles. An arrival at three miles is over the threshold in about a minute and a quarter. A departure needs about forty seconds from the clearance until it is airborne."),
 S("So with four miles, it goes. With two miles, it waits. With three, only if it is lined up and rolls at once: immediate takeoff.",ask="s2-gap"),
 S("If you see that it will not work after you have cleared it, and it is still slow: cancel takeoff clearance, with the reason.",A("show_reference_card",rule="cancel-takeoff"),ask="s2-cancel"),
 S("There is more than one good answer to most of these. I look at whether it was safe and whether nobody waited without a reason."),
],"KRDU",quiz="s2-gap s2-cancel",exercise="twr-mixed-ex",limits=NOTE)
module("twr-pattern","s2","The traffic pattern",8,3,"twr-runway","visual-separation landing-clearance same-runway-arr","Sequence a small aircraft in the pattern with airliners.",[
 S("A private pilot practises landings. It flies a rectangle beside the runway and calls you on the downwind. You give it its place: number two, follow the Boeing on a three mile final, and it says whether it has it in sight.",A("show_reference_card",rule="visual-separation"),ask="s2-pattern"),
 S("If it does not fit, extend its downwind and tell it that you will call its base turn. Or have it circle, if there is room."),
 S("And watch the wake. A small aircraft behind a big one gets a warning, always.",A("show_reference_card",rule="wake-dep")),
],"KRDU",quiz="s2-pattern",limits=NOTE+" At Raleigh, pattern traffic leaves the simulation after takeoff. To practise the pattern, work the tower at Richmond or Norfolk in your career, where it is flown.")
def E(id,title,kind,brief,minutes,rate,shows,**k): ex(id,title,kind,brief,T,minutes,rate,shows,flow="northeast",**k)
TO=("twr-heading","takeoff clearance with a heading","clearance.issued",{"text":"heading"},4)
LD=("twr-runway","landing clearance","clearance.issued",{"text":"cleared to land"},4)
E("twr-demo","Tower, shown","tower","The instructor works departures and arrivals.",15,34,[TO[:4]+(1,)],score=0,aircraft=1,errors=0.5,calm=True)
E("twr-dep-ex","Departures only","tower","One after the other, each on its heading.",30,24,[TO],only="departures",allow=1,calm=True)
E("twr-arr-ex","Arrivals only","tower","A row of arrivals.",30,20,[LD],only="arrivals",allow=1,calm=True)
E("twr-mixed-ex","Departures between arrivals","tower","Both, with not much room.",35,24,[TO,LD],allow=1,calm=True,solutions="A departure may go before or after an arrival; both count if the space is there.")
E("s2-check","S2 check: tower","tower","A normal hour in the tower. Nobody helps you.",40,24,[TO[:4]+(5,),LD[:4]+(5,)],score=75,aircraft=10,allow=1)
s="s2"
q("s2-heading",s,"twr-heading","vzdc-rdu-tower","Runway 5L, a jet over HOOKZ, the south sector. Which heading?",["035","Runway heading","210","360"],1,"Jets for the south fly runway heading in the northeast flow.")
q("s2-words",s,"radio-phrase","takeoff-phrase","When do you say the word takeoff?",["In every transmission","Only to clear or cancel one","When it taxis","On the phone only"],1,"So that nobody takes it for a clearance.")
q("s2-wake",s,"twr-wake","wake-dep","A regional jet is behind a Boeing 777 on the same runway. What do you do?",["Clear it at once","Wait for the time in the table","Give it another heading and clear it","Ask it to be careful"],1,"It is separated by time for the wake.")
q("s2-luaw",s,"twr-luaw","luaw","When may a departure line up and wait?",["Whenever it is ready","When it can go within about 90 seconds and nobody is cleared to land there","Always at night","Only the first of the day"],1,"It is for a short time, and not with an arrival cleared to land.")
q("s2-release",s,"twr-heading","vzdc-rdu-release","After a go-around at Raleigh, what about the next departure?",["It goes as always","It needs a release from departure control","It waits 10 minutes","It is cancelled"],1,"Automatic releases end with a go-around.")
q("s2-land",s,"twr-runway","landing-clearance","What belongs in a landing clearance?",["The runway","The gate","The code","The altitude"],0,"Cleared to land with the runway.")
q("s2-behind",s,"twr-runway","same-runway-arr","An airliner is still on the runway and the next one is half a mile out. What do you do?",["Clear it to land","Send it around","Wait and see","Ask the first one why"],1,"There is not enough time for the runway to be clear.")
q("s2-goaround",s,"twr-heading","vzdc-rdu-release","To what altitude does a jet go around at Raleigh?",["2,000","3,000","4,000","6,000"],2,"Four thousand for jets, two thousand for the others.")
q("s2-gap",s,"twr-runway","same-runway-arr","An arrival is two miles out, a departure is holding short. What do you do?",["Clear the departure","Wait until the arrival has landed","Send the arrival around","Line it up"],1,"There is about a minute left, which is not enough to be safe.")
q("s2-cancel",s,"twr-runway","cancel-takeoff","How do you stop a departure that has just begun to roll slowly?",["Hold short","Cancel takeoff clearance, and the reason","Stop","Taxi off"],1,"These are the words, with the reason after them.")
q("s2-pattern",s,"twr-runway","visual-separation","What do you need before a small aircraft may follow another one by itself?",["Its speed","That it has the traffic in sight","Its code","Nothing"],1,"It keeps itself apart only from what it sees.")
q("s2-coord",s,"twr-heading","vzdc-rdu-tower","You want to use a heading that is not on the list. What first?",["Just give it","Agree on it with departure control","Ask the crew","Ask ground"],1,"Departure control plans with the standard ones.")
q("s2-identify",s,"coord-phone","vzdc-rdu-tower","When do you send a departure to departure control at Raleigh?",["On the runway","When you see it on your display near the end of the runway","At 10,000 feet","At the gate"],1,"The tower checks that it is seen by radar first.")
q("s2-info",s,"gnd-atis","weather-duty","The wind has turned and the other direction would be better. What do you do?",["Nothing","Plan a runway change with ground and approach","Close the airport","Let every crew choose"],1,"It is agreed on, with a last aircraft for the old direction.")
q("s2-noluaw",s,"twr-luaw","luaw-combined","You work tower and ground together. May you use line up and wait?",["Yes","No","Only for jets","Only at night"],1,"Not while the tower is combined with another position.")
q("s2-rolling",s,"twr-runway","same-runway-dep","When may the next departure roll behind an airliner of the same kind, without wake?",["When the first has begun to roll","When the first is airborne and far enough ahead","When the first is on departure's frequency","After two minutes"],1,"It has to be in the air with the distance for its category, or past the end.")
q("s2-exit",s,"gnd-runway","vzdc-rdu-tower","An arrival has to cross another runway in use to get to its gate. Who takes it across?",["Ground","The tower, before it goes to ground","The ramp","Nobody"],1,"It leaves your frequency when it has crossed.")
oral("s2-o-luaw",s,"twr-luaw","luaw","When may you use line up and wait, and when not?",["90|ninety|soon|short","land|arrival|combined|final"],"For a departure that will go within about 90 seconds, not with an arrival cleared to land there and not on a combined position.")
oral("s2-o-ga",s,"twr-heading","vzdc-rdu-release","A jet goes around. Tell me everything you do.",["4000|4 000|four thousand|altitude|climb","heading","departure|approach|release|coordinate|tell|call"],"Heading and four thousand feet, tell departure control, and ask for a release for the next departure.")
oral("s2-o-wake",s,"twr-wake","wake-dep","Why does a small jet wait behind a heavy one?",["wake|turbulence|vortex|vortices"],"For its wake turbulence.")
oral("s2-o-head",s,"twr-heading","vzdc-rdu-tower","Runways five are in use. Which headings do jets get, for the north sector and for the south?",["035|0 3 5|zero three five|35","runway heading"],"Zero three five for the north, runway heading for the south.")
