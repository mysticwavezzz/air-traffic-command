from a import *
module("cic-shift","cic","In charge of a shift",12,3,"sup-shift coord-phone","in-charge combining active-runway rest","Decide on runways, positions and breaks.",[
 S("Somebody is always in charge. When there is no supervisor, one of the controllers is, besides their own position.",A("show_reference_card",rule="in-charge"),ask="sp-incharge"),
 S("The first decision is the runway. Wind first, then what is coming. If you change it, everybody has to know the last aircraft for the old direction.",A("show_reference_card",rule="active-runway"),ask="sp-runway"),
 S("The second is who works what. Combine positions when it is quiet, and split them before it gets busy, not after. The program tells you how much each one has to do.",A("show_reference_card",rule="combining"),ask="sp-combine"),
 S("The third is rest. Nobody works for hours without a break, and you say so to your friends as well.",A("show_reference_card",rule="rest")),
 S("Practise it in your career: every tower shift there lets you change runways, combine positions and ask for relief."),
],quiz="sp-incharge sp-runway sp-combine",limits="It is practised in the career. There is no separate check.")
module("sup-unusual","cic","When something goes wrong",12,4,"gen-unusual sup-shift","emergency lost-comm pilot-deviation","Handle an emergency, a lost radio and a deviation.",[
 S("An emergency. Get three things: what is wrong, what they want, and how much fuel and how many people. The first two now, the rest when the crew has time.",A("show_reference_card",rule="emergency"),ask="sp-emergency"),
 S("Give it what it needs, clear the way, and tell the next controller before the aircraft gets there. Then leave the crew alone. It is busy."),
 S("An aircraft without a radio does something you know: it is in the rules. Keep the others away from it.",A("show_reference_card",rule="lost-comm")),
 S("If a pilot did something wrong, you deal with the traffic first. Afterwards you tell the pilot, calmly, that it may be a deviation, and you write it down. You do not argue on the frequency.",A("show_reference_card",rule="pilot-deviation"),ask="sp-deviation"),
],quiz="sp-emergency sp-deviation")
module("mentor-teach","mentor","How to teach a session",12,3,"gen-network","vzdc-training-path vzdc-written","Brief, watch, help as little as needed, and debrief.",[
 S("A session has three parts. Before: what we do today and what counts as good. During: watch. After: talk about it. The third part is where people learn."),
 S("While they work, say little. If it is safe, let a mistake happen and see whether they notice. If it is not safe, take over at once, and say so clearly.",ask="sp-takeover"),
 S("After it, two or three things, not twelve. Begin with what went well, and mean it. For each mistake: what happened, what the rule is, what to do next time."),
 S("If you were the teacher, you are not the examiner. Somebody else checks, so that it means something. And a check that is not passed says what was missing, in words.",A("show_reference_card",rule="vzdc-training-path"),ask="sp-examiner"),
 S("Practise it on yourself. Open one of your sessions in the lesson history, read its timeline, and write the debriefing as a note before you look at mine."),
],quiz="sp-takeover sp-examiner",limits="There are no other students in this version, so you review your own sessions.")
module("tmu-flow","tmu","Departure times and spacing",10,4,"twr-heading ctr-sector","flow-time first-served","Read a flow program and work with it.",[
 S("When more want to arrive somewhere than it can take, departures get a time. The delay is taken on the ground, where it is cheap.",A("show_reference_card",rule="flow-time"),ask="sp-flow"),
 S("Your part is the last few minutes: a departure with a time should be at the runway a little before it, not half an hour, and not behind three others."),
 S("Between sectors it is called miles in trail. The one who asks has a reason. If you cannot do it, you say so early.",A("show_reference_card",rule="speed-control")),
],quiz="sp-flow",limits="Flow programs come up in the career by themselves.")
module("tmu-data","tmu","The data-side position",0,4,"coord-phone","handoff","Plan ahead beside a radar controller.",unavailable="The second seat at a center sector is not simulated in this version.")
for c in ("cic","mentor","tmu"): pass
q("sp-incharge","cic","sup-shift","in-charge","No supervisor is on. Who is in charge?",["Nobody","A controller who is named as in charge","The oldest pilot","The center"],1,"Somebody is always named.")
q("sp-runway","cic","sup-shift","active-runway","What decides the runway first?",["The wind","The shortest taxi","The time","Tradition"],0,"The wind, and then traffic and noise.")
q("sp-combine","cic","sup-shift","combining","When do you split a combined position?",["Before it gets busy","When it is lost already","Never","At the hour"],0,"Splitting costs attention, which you have only before.")
q("sp-emergency","cic","gen-unusual","emergency","What do you ask a crew with an emergency first?",["What is wrong and what they want to do","The number of the licence","Its gate","The cargo"],0,"Then fuel and people on board.")
q("sp-deviation","cic","gen-unusual","pilot-deviation","A pilot crossed a hold line. What comes first?",["Arguing","The traffic; the pilot is told afterwards","The report","The newspaper"],1,"Make it safe first.")
q("sp-takeover","mentor","gen-network","duty-priority","When does a mentor take over from a student?",["At each mistake","When it is not safe any more","Never","When they are bored"],1,"And they say so clearly.")
q("sp-examiner","mentor","gen-network","vzdc-training-path","Who gives the check?",["The one who taught","Somebody qualified who did not teach it","A friend","The student"],1,"It is independent.")
q("sp-flow","tmu","twr-heading","flow-time","Why do departures get a time?",["To arrive when there is room","For the airline's schedule","For the lights","By chance"],0,"The delay is taken on the ground.")
