package course

import "testing"

func TestDynamicCourseStepsEmptyQuestionEndpoint(t *testing.T) {
	html := `
<section class="page-item page-start"><a class="btn-start"></a></section>
<section class="page-item page-1"><a class="btn-next"></a></section>
<section class="page-item page-2"><a class="btn-next"></a></section>
<section class="page-item page-3"><a class="btn-ce"></a></section>
`
	script := `
function BtnFn(Btn, a, b) {
  if (Btn == ".btn-start") {
    callApinext("next", 2);
  } else if (Btn == ".btn-ce") {
    callApinext("next", 2);
    callApinext("prev", 2);
  } else {
    callApinext("next", 2);
  }
}
BtnFn(".btn-start", ".page-start", ".page-1");
BtnFn(".btn-next", ".page-1", ".page-2");
BtnFn(".btn-next", ".page-2", ".page-3");
getQuestions().then(function(res) {
  if (res.examQuestionList.length > 0) {
    BtnFn(".btn-ce", ".page-3", ".page-aq00");
  } else {
    $(".page-3").addClass("page-reciprocal");
    $(".page-3 .btn-ce").addClass("btn-next-end").removeClass("btn-ce");
  }
});
`
	for _, hasQuestions := range []bool{false, true} {
		middle, finish, ok, err := DynamicCourseSteps(html, script, hasQuestions, 2)
		if err != nil || !ok || middle != 5 || finish != 6 {
			t.Fatalf("hasQuestions=%t: middle=%d finish=%d ok=%t err=%v", hasQuestions, middle, finish, ok, err)
		}
	}
}

func TestDynamicCourseStepsNumericEndpoint(t *testing.T) {
	html := `<section class="page-item page-1"></section>
<section class="page-item page-2"></section>
<section class="page-item page-3"></section>
<section class="page-item page-4"></section>
<div class="btn-next-prev"></div>`
	script := `$(".page-active").next().addClass("page-active");
$(".page-3").addClass("page-reciprocal");`
	middle, finish, ok, err := DynamicCourseSteps(html, script, false, 2)
	if err != nil || !ok || middle != 3 || finish != 4 {
		t.Fatalf("numeric endpoint: middle=%d finish=%d ok=%t err=%v", middle, finish, ok, err)
	}
}
