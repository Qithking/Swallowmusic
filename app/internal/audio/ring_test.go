package audio

import "testing"

func TestRingWriteRead(t *testing.T) {
	r := NewRing(8) // 容量向上取 2 的幂 = 8
	in := []float32{1, 2, 3, 4, 5}
	if n := r.Write(in); n != 5 {
		t.Fatalf("Write=%d want 5", n)
	}
	if r.Available() != 5 {
		t.Errorf("Available=%d want 5", r.Available())
	}
	out := make([]float32, 5)
	if n := r.Read(out); n != 5 {
		t.Fatalf("Read=%d want 5", n)
	}
	for i, v := range out {
		if v != float32(i+1) {
			t.Errorf("out[%d]=%v want %d", i, v, i+1)
		}
	}
	if r.Available() != 0 {
		t.Error("读空后应为 0")
	}
}

func TestRingWrapAndFull(t *testing.T) {
	r := NewRing(4)
	// 先消耗一点制造非零游标
	tmp := make([]float32, 2)
	r.Write([]float32{9, 9})
	r.Read(tmp)
	// 写满（容量 4）
	if n := r.Write([]float32{1, 2, 3, 4, 5}); n != 4 {
		t.Errorf("满时 Write=%d want 4", n)
	}
	// 读回应保序且环绕正确
	out := make([]float32, 4)
	r.Read(out)
	if out[0] != 1 || out[3] != 4 {
		t.Errorf("环绕读错: %v", out)
	}
}

func TestRingReset(t *testing.T) {
	r := NewRing(8)
	r.Write([]float32{1, 2, 3})
	r.Reset()
	if r.Available() != 0 {
		t.Error("Reset 后应空")
	}
}
