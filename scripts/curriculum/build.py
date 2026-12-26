"""Write atc/academy/curriculum.json from the lessons in this folder.
usage: python3 scripts/curriculum/build.py"""
from a import *
import obs,s1,s2,s3,c1,sp,json,pathlib
def paper(id,title,course,kind,n,p): return dict(id=id,title=title,course=course,kind=kind,questions=n,**{"pass":p})
C["exams"]=[paper("obs-written","Basic examination","obs","written",12,80),
 paper("s1-written","S1 written examination","s1","written",15,80),paper("s1-oral","S1 oral examination","s1","oral",4,75),
 paper("s2-written","S2 written examination","s2","written",12,80),paper("s2-oral","S2 oral examination","s2","oral",3,75),
 paper("s3-written","S3 written examination","s3","written",12,80),paper("s3-oral","S3 oral examination","s3","oral",3,75),
 paper("c1-written","C1 written examination","c1","written",10,80),paper("c1-oral","C1 oral examination","c1","oral",3,66)]
C["modules"]=M;C["exercises"]=X;C["questions"]=Q
out=pathlib.Path(__file__).resolve().parents[2]/"atc/academy/curriculum.json"
json.dump(C,open(out,"w"),indent=1,ensure_ascii=False)
print(len(M),"modules",len(X),"exercises",len(Q),"questions",sum(len(m.get("steps",[])) for m in M),"steps")
